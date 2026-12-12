package polygen

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
)

// The real grammars must always produce a complete kobold. Generation is
// random, so we try many times, like ->repeat(25) in the Pest suite.
func TestEmbeddedGrammars(t *testing.T) {
	g, err := New(Embedded())
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []domain.Language{"it", "en"} {
		if !g.Supports(lang) {
			t.Fatalf("missing grammar for %q", lang)
		}
		for i := 0; i < 500; i++ {
			k, err := g.Generate(context.Background(), lang)
			if err != nil {
				t.Fatalf("%s, run %d: %v", lang, i, err)
			}
			if k.Name == "" || k.Story == "" || k.Job == "" {
				t.Fatalf("%s, run %d: incomplete kobold %+v", lang, i, k)
			}
		}
	}
	if g.Supports("fr") {
		t.Fatal("fr should not be supported")
	}
}

// fstest.MapFS is an in-memory file system: handy to test the adapter
// with tiny grammars instead of the real ones.
func TestNewErrors(t *testing.T) {
	t.Run("no default language", func(t *testing.T) {
		_, err := New(fstest.MapFS{"kobold_json_en.grm": {Data: []byte(`S ::= x;`)}})
		if !errors.Is(err, domain.ErrGrammarUnavailable) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("syntax error", func(t *testing.T) {
		_, err := New(fstest.MapFS{"kobold_json_it.grm": {Data: []byte(`S ::= (x;`)}})
		if !errors.Is(err, domain.ErrGrammarUnavailable) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestMalformedOutput(t *testing.T) {
	for name, src := range map[string]string{
		"not json":      `S ::= hello;`,
		"missing field": `S ::= "{\"KoboldName\":\"x\"}";`,
	} {
		t.Run(name, func(t *testing.T) {
			g, err := New(fstest.MapFS{"kobold_json_it.grm": {Data: []byte(src)}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = g.Generate(context.Background(), "it")
			if !errors.Is(err, domain.ErrMalformedOutput) {
				t.Fatalf("err = %v, want ErrMalformedOutput", err)
			}
		})
	}
}

func TestEmptySurnameIsValid(t *testing.T) {
	k, err := decode(`{"KoboldName":"a","KoboldSurname":"","KoboldOrigin":"b","KoboldColor":"c","SpecialTrait":"d","KoboldKinship":"e","KoboldDish":"f","KoboldStory":"g","KoboldJob":"h"}`)
	if err != nil {
		t.Fatal(err)
	}
	if k.Surname != "" || k.Job != "h" {
		t.Fatalf("got %+v", k)
	}
}
