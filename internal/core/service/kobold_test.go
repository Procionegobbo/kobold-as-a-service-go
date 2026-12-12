package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
)

// fakeGenerator is a hand written test double for ports.KoboldGenerator.
// In Go there is no Mockery-style magic needed: any type with the right
// methods satisfies the interface.
type fakeGenerator struct {
	langs  map[domain.Language]bool
	err    error
	called domain.Language
}

func (f *fakeGenerator) Supports(l domain.Language) bool { return f.langs[l] }

func (f *fakeGenerator) Languages() []domain.Language { return []domain.Language{"en", "it"} }

func (f *fakeGenerator) Generate(_ context.Context, l domain.Language) (domain.Kobold, error) {
	f.called = l
	if f.err != nil {
		return domain.Kobold{}, f.err
	}
	return domain.Kobold{Name: "Kandr-" + string(l)}, nil
}

func newFake() *fakeGenerator {
	return &fakeGenerator{langs: map[domain.Language]bool{"it": true, "en": true}}
}

func TestGenerate(t *testing.T) {
	tests := []struct {
		in       string
		wantLang domain.Language
	}{
		{"", "it"},
		{"it", "it"},
		{"en", "en"},
		{"EN", "en"},
		{"fr", "it"}, // unknown language: fallback to the default
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			gen := newFake()
			k, lang, err := NewKoboldService(gen).Generate(context.Background(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if lang != tt.wantLang || gen.called != tt.wantLang || k.Name != "Kandr-"+string(tt.wantLang) {
				t.Fatalf("got lang %q, generator called with %q, kobold %+v; want %q", lang, gen.called, k, tt.wantLang)
			}
		})
	}
}

func TestGenerateInvalidLanguage(t *testing.T) {
	gen := newFake()
	_, _, err := NewKoboldService(gen).Generate(context.Background(), "ita")
	if !errors.Is(err, domain.ErrInvalidLanguage) {
		t.Fatalf("err = %v, want ErrInvalidLanguage", err)
	}
	if gen.called != "" {
		t.Fatal("the generator must not be called for an invalid language")
	}
}

func TestGenerateError(t *testing.T) {
	gen := newFake()
	gen.err = domain.ErrMalformedOutput
	_, _, err := NewKoboldService(gen).Generate(context.Background(), "it")
	if !errors.Is(err, domain.ErrMalformedOutput) {
		t.Fatalf("err = %v, want ErrMalformedOutput", err)
	}
}
