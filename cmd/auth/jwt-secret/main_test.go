package main

import (
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	if len(charset) != 64 {
		t.Fatal("expected 64-character alphabet for unbiased 6-bit sampling")
	}

	seen := make(map[rune]bool)

	for _, char := range charset {
		if seen[char] {
			t.Fatalf("duplicate alphabet character %q", char)
		}

		seen[char] = true
	}

	for _, length := range []int{1, 32, 256} {
		secret, err := String(length)

		if err != nil {
			t.Fatal(err)
		}

		if len(secret) != length {
			t.Fatalf("got length %d, want %d", len(secret), length)
		}

		for _, char := range secret {
			if !strings.ContainsRune(charset, char) {
				t.Fatalf("unexpected character %q", char)
			}
		}
	}
}

func TestStringInvalidLength(t *testing.T) {
	for _, length := range []int{0, -1, 1048577} {
		_, err := String(length)

		if err == nil {
			t.Fatalf("expected error for length %d", length)
		}
	}

}
