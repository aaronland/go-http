# go-http/v5/altcha

Go package providing middleware which requires visitors to solve an [ALTCHA](https://altcha.org) proof-of-work challenge. Sessions are stored in a signed cookie so no database is necessary.

## Example

_Error handling has been omitted for the sake of brevity._

```
gate, _ := altcha.NewGate(ctx, "altcha://?audience=example&secret={SECRET}&session-secret={SESSION_SECRET}")

mux := http.NewServeMux()

// The challenge, verification and asset routes. These must not be gated.
mux.Handle(gate.Prefix(), gate.Handler())

mux.Handle("/", altcha.EnsureSessionHandler(gate, app))
```

A working server is in [cmd/altcha/example](../cmd/altcha/example):

```
$> go run -mod vendor cmd/altcha/example/main.go
```

## Gate URIs

`null://` lets every request through.

`debug://?{PARAMETERS}` is an `altcha://` gate with randomly generated secrets, for local development. It accepts the parameters below, except that `secret` and `session-secret` are always replaced, `audience` defaults to `debug` and `secure` defaults to `false`. Sessions do not survive a restart.

`altcha://?{PARAMETERS}` accepts the following parameters:

| Name | Required | Default | Description |
| --- | --- | --- | --- |
| `secret` | yes | | Key used to sign challenges, at least 32 characters. |
| `session-secret` | yes | | Key used to sign session cookies, at least 32 characters and different from `secret`. |
| `audience` | yes | | Name of the service sessions are valid for. Letters, numbers, `-` and `_`. |
| `key-secret` | no | | If set, verifying a solution is cheap but issuing a challenge requires a key derivation. |
| `algorithm` | no | `PBKDF2/SHA-256` | `PBKDF2/SHA-{256,384,512}` or `SHA-{256,384,512}`. |
| `cost` | no | `5000` | Iterations for each key derivation. Test this on slow devices. |
| `max-counter` | no | `512` | With `key-secret`, the most derivations a client may need to try. |
| `challenge-ttl` | no | `5m` | How long a challenge may be solved for. |
| `session-ttl` | no | `4h` | How long a session lasts. It is not renewed. |
| `secure` | no | `true` | Set to `false` for local development over HTTP. |
| `domain` | no | | Cookie `Domain`, to share sessions with other hosts in that domain. By default only the host which set the cookie receives it. |
| `prefix` | no | `/_altcha/` | URL path the gate's routes are served from. |
| `rate-limit` | no | | Requests each session may make in a clock minute. See [Rate limiting](#rate-limiting). |

Since the URI contains secrets, read it from an environment variable or secret store rather than the command line.

## Behaviour

* Requests without a session receive `401 Unauthorized`: a challenge page for browser navigations and a JSON error otherwise. Scripts on gated pages should reload the page when they receive one.
* Use `EnsureSessionHandlerWithOptions` to exempt requests or replace the challenge page.
* CORS preflight requests are not exempt. Wrap the gate in your CORS handler, not the other way round.
* The widget runs its workers from `blob:` URLs, which any `Content-Security-Policy` needs to allow.

## Rate limiting

With `?rate-limit=60` each session may make 60 requests in each clock minute, after which it receives `429 Too Many Requests` with a `Retry-After` header. Because copies of a cookie share one `sid`, they also share one allowance.

* Every request which needs a session counts, including any images or scripts you gate. Requests matched by `Exempt` do not.
* Counts are held in memory. Each server keeps its own, and they are lost on restart.
* Since counts reset on the minute, a session can make up to twice the limit in a short burst spanning two minutes.
* Custom middleware needs to call `Gate.RateLimit` as well as `Gate.HasSession`.

## Session cookies

The cookie is named `altcha_session_{audience}` and its value is:

```
base64url(claims) "." base64url(HMAC-SHA256(claims, session-secret))
```

Both parts are unpadded. The claims are JSON, for example:

```
{"v":1,"aud":"example","exp":1798300000,"sid":"b44faf54833f55820c7654be40a1fbe6"}
```

| Claim | Description |
| --- | --- |
| `v` | Version of the cookie format, currently `1`. |
| `aud` | The gate's `audience`. |
| `exp` | When the session ends, in Unix seconds. |
| `sid` | Session ID. It is unique to one solved challenge, so submitting a solution again yields the same ID. Treat it as an opaque string. |

Go code can create a session cookie itself with `(*altcha.ProofOfWorkGate).NewSessionCookie`. This does not check for a solved challenge.

## Validating cookies in another server

Give the other server the same `session-secret` (after any URL decoding) and `audience`, and if it runs on a different host set `domain` to a domain both hosts belong to. It does not need any ALTCHA code. It must check the signature and that `v` is `1`, `aud` is its audience, `exp` is in the future and `sid` is not empty.

Anything holding `session-secret` can also create sessions. The other server can not issue challenges, so visitors without a session need to get one from the gate first. The gate's challenge page does not redirect back to other hosts.

### PHP reference implementation

```php
<?php

// Returns the claims of a valid session cookie value, otherwise null.
function altcha_claims(string $value, string $secret, string $audience): ?array {

    $parts = explode('.', $value);

    if (count($parts) !== 2) {
        return null;
    }

    [$payload, $mac] = array_map(fn($s) => base64_decode(strtr($s, '-_', '+/'), true), $parts);

    if ($payload === false || $mac === false) {
        return null;
    }

    // Check the signature before looking at anything in the payload.
    if (!hash_equals(hash_hmac('sha256', $payload, $secret, true), $mac)) {
        return null;
    }

    $c = json_decode($payload, true);

    if (!is_array($c)
        || ($c['v'] ?? null) !== 1
        || ($c['aud'] ?? null) !== $audience
        || !is_int($c['exp'] ?? null) || $c['exp'] <= time()
        || !is_string($c['sid'] ?? null) || $c['sid'] === '') {
        return null;
    }

    return $c;
}

$secret = getenv('ALTCHA_SESSION_SECRET');
$audience = 'example';

// Never continue without the secret: cookies signed with an empty key could be forged by anyone.
if ($secret === false || strlen($secret) < 32) {
    http_response_code(500);
    exit;
}

$value = $_COOKIE["altcha_session_$audience"] ?? null;
$claims = is_string($value) ? altcha_claims($value, $secret, $audience) : null;

if ($claims === null) {
    http_response_code(401);
    exit;
}
```

If a browser sends more than one cookie with this name (for example one with and one without a `domain`) PHP only sees the first.

To also rate limit each session, using the [APCu](https://www.php.net/apcu) extension, add:

```php
// Allow each session $limit requests in each clock minute.
function altcha_within_limit(string $sid, int $limit = 60): bool {
    $key = "altcha:$sid:" . intdiv(time(), 60);
    apcu_add($key, 0, 60);
    return apcu_inc($key) <= $limit;
}

if (!altcha_within_limit($claims['sid'])) {
    http_response_code(429);
    exit;
}
```

This counts separately from the gate's `rate-limit`, so one session has an allowance on each server. A combined limit needs a shared store or a proxy in front of the servers.

## Limitations

There is no database, so:

* A session cookie can be copied and used by any number of clients until it expires, and can not be revoked except by changing `session-secret`, which ends every session.
* A solution can be submitted more than once before the challenge expires. Every session it yields ends at the same time.
* `rate-limit` only applies to requests with a session. Limit the gate's own routes, especially `{prefix}challenge`, in front of the server.
