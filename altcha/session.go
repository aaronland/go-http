package altcha

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const session_version = 1

// session_claims is the payload of a session cookie. A session cookie value takes the form of:
//
//	base64url(claims) "." base64url(HMAC-SHA256(claims, session_secret))
//
// Both parts are unpadded so that the value can be checked by programs written in other languages.
type session_claims struct {
	Version  int    `json:"v"`
	Audience string `json:"aud"`
	Expires  int64  `json:"exp"`
	// SessionID is unique to one solved challenge, for use as (for example) a rate limiting key.
	SessionID string `json:"sid"`
}

func sessionMAC(payload []byte, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return mac.Sum(nil)
}

func encodeSession(claims *session_claims, secret string) (string, error) {

	payload, err := json.Marshal(claims)

	if err != nil {
		return "", fmt.Errorf("Failed to marshal session claims, %w", err)
	}

	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(sessionMAC(payload, secret)), nil
}

// validSession returns the session ID of 'value', and true, if it is correctly signed, was issued for
// 'audience' and has not expired.
func validSession(value string, secret string, audience string, now time.Time) (string, bool) {

	str_payload, str_mac, ok := strings.Cut(value, ".")

	if !ok {
		return "", false
	}

	enc := base64.RawURLEncoding

	payload, err := enc.DecodeString(str_payload)

	if err != nil {
		return "", false
	}

	mac, err := enc.DecodeString(str_mac)

	if err != nil {
		return "", false
	}

	if !hmac.Equal(mac, sessionMAC(payload, secret)) {
		return "", false
	}

	var claims session_claims

	err = json.Unmarshal(payload, &claims)

	if err != nil {
		return "", false
	}

	if claims.Version != session_version || claims.Audience != audience || claims.Expires <= now.Unix() || claims.SessionID == "" {
		return "", false
	}

	return claims.SessionID, true
}
