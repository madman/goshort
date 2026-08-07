package shortcode

import (
	"crypto/rand"
	"fmt"
)

const (
	// DefaultLength defines the standard length for generated short codes.
	DefaultLength = 8

	// base62Alphabet contains all 62 ASCII alphanumeric characters.
	base62Alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

// Generator defines the interface for generating unique short codes.
type Generator interface {
	Generate() (string, error)
}

// RandomGenerator implements Generator using crypto/rand to pick characters from Base62 alphabet.
type RandomGenerator struct {
	length int
}

// NewRandomGenerator creates a new RandomGenerator with the specified code length.
func NewRandomGenerator(length int) *RandomGenerator {
	if length <= 0 {
		length = DefaultLength
	}
	return &RandomGenerator{
		length: length,
	}
}

// Generate generates a random Base62 short code of the configured length.
func (g *RandomGenerator) Generate() (string, error) {
	bytes := make([]byte, g.length)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random shortcode: %w", err)
	}

	alphabetLen := byte(len(base62Alphabet))
	for i := 0; i < g.length; i++ {
		bytes[i] = base62Alphabet[bytes[i]%alphabetLen]
	}

	return string(bytes), nil
}
