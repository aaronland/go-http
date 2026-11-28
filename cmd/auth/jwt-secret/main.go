// Command jwt-secret prints a random string suitable for use as a JWT signing secret.
package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/aaronland/go-string/random"
)

const charset = "abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789" +
	"-_"

// String returns a cryptographically random string of 'length' characters drawn from the default character set.
func String(length int) (string, error) {
	b, err := random.Bytes(length)

	if err != nil {
		return "", fmt.Errorf("Failed to generate signing secret, %w", err)
	}

	// The 64-character alphabet divides 256 evenly, so this mapping is unbiased.
	for i, v := range b {
		b[i] = charset[int(v)%len(charset)]
	}

	return string(b), nil
}

func main() {

	var length int

	flag.IntVar(&length, "length", 256, "Number of characters in the signing secret (1 to 1048576).")
	flag.Parse()

	secret, err := String(length)

	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%s", secret)
}
