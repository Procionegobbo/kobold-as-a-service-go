package domain

import (
	"errors"
	"testing"
)

// Table driven test: the idiomatic Go way to cover many cases, like a Pest
// dataset.
func TestParseLanguage(t *testing.T) {
	tests := []struct {
		in      string
		want    Language
		wantErr bool
	}{
		{"", DefaultLanguage, false},
		{"it", "it", false},
		{"en", "en", false},
		{"EN", "en", false},
		{"fr", "fr", false}, // well formed: fallback is the service's job
		{"ita", "", true},
		{"1t", "", true},
		{"42", "", true},
		{"è", "", true}, // two bytes, but not two ASCII letters
		{"e", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseLanguage(tt.in)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidLanguage) {
					t.Fatalf("ParseLanguage(%q) error = %v, want ErrInvalidLanguage", tt.in, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("ParseLanguage(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
			}
		})
	}
}
