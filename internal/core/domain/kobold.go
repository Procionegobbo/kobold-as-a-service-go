// Package domain holds the business types of the service: what a kobold is
// and which languages it can be described in. It imports nothing outside
// the standard library and knows nothing about HTTP, Polygen or JSON.
package domain

import (
	"errors"
	"strings"
)

// Kobold is a generated character sheet.
type Kobold struct {
	Name    string
	Surname string // may be empty: some kobolds have no surname
	Origin  string
	Color   string
	Trait   string
	Kinship string
	Dish    string
	Story   string
	Job     string
}

// Language is a two letter, lower case language code such as "it".
type Language string

// DefaultLanguage is used when the caller asks for none, or for one that
// has no grammar.
const DefaultLanguage Language = "it"

// ErrInvalidLanguage means the code is not made of exactly two letters.
var ErrInvalidLanguage = errors.New("the language must be exactly two letters")

// ParseLanguage validates a language code coming from the outside world.
// An empty string means "no preference" and gives DefaultLanguage.
// Upper case is accepted and normalised ("EN" becomes "en").
func ParseLanguage(s string) (Language, error) {
	if s == "" {
		return DefaultLanguage, nil
	}
	if len(s) != 2 || !isLetter(s[0]) || !isLetter(s[1]) {
		return "", ErrInvalidLanguage
	}
	return Language(strings.ToLower(s)), nil
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
