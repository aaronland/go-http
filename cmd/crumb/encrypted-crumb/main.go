// Command encrypted-crumb prints a new URI suitable for instantiating an `EncryptedCrumb` instance.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/aaronland/go-http/v5/crumb"
)

func main() {

	ttl := flag.Int("ttl", 3600, "Time to live (in seconds)")
	key := flag.String("key", "", "Key to use when generating crumb base (required)")

	flag.Parse()

	if *key == "" {
		log.Fatal("The -key flag is required")
	}

	ctx := context.Background()

	uri, err := crumb.NewRandomEncryptedCrumbURI(ctx, *ttl, *key)

	if err != nil {
		log.Fatalf("Failed to generate crumb URI, %v", err)
	}

	fmt.Println(uri)
}
