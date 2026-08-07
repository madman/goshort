package shortcode_test

import (
	"strings"
	"testing"

	"github.com/madman/goshort/internal/shortcode"
)

func TestRandomGenerator_Generate(t *testing.T) {
	gen := shortcode.NewRandomGenerator(8)

	codes := make(map[string]bool)
	const count = 1000

	alphabet := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	for i := 0; i < count; i++ {
		code, err := gen.Generate()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(code) != 8 {
			t.Errorf("expected code length 8, got %d for code %q", len(code), code)
		}

		for _, char := range code {
			if !strings.ContainsRune(alphabet, char) {
				t.Errorf("character %q in code %q is not in Base62 alphabet", char, code)
			}
		}

		codes[code] = true
	}

	// Verify randomness (no high duplicate count out of 1000)
	if len(codes) < count*99/100 {
		t.Errorf("too many collisions generated: got %d unique out of %d", len(codes), count)
	}
}

func TestNewRandomGenerator_DefaultLength(t *testing.T) {
	gen := shortcode.NewRandomGenerator(0)
	code, err := gen.Generate()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(code) != shortcode.DefaultLength {
		t.Errorf("expected default length %d, got %d", shortcode.DefaultLength, len(code))
	}
}
