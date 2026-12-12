// Package polygen is the driven adapter that generates kobolds with the
// Polygen engine (github.com/Procionegobbo/polygen-go).
//
// Each language has a grammar named kobold_json_<lang>.grm whose start
// symbol S produces a JSON object. The grammars are embedded in the binary,
// but any fs.FS can be used instead (for example os.DirFS to try new
// grammars without recompiling).
package polygen

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	pg "github.com/Procionegobbo/polygen-go"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

//go:embed grammars/*.grm
var embedded embed.FS

// Embedded returns the grammars shipped with the binary.
func Embedded() fs.FS {
	sub, err := fs.Sub(embedded, "grammars")
	if err != nil {
		panic(err) // cannot happen: the directory is embedded above
	}
	return sub
}

const (
	filePrefix = "kobold_json_"
	fileSuffix = ".grm"
)

// Generator implements ports.KoboldGenerator.
type Generator struct {
	grammars map[domain.Language]*pg.Grammar
}

var _ ports.KoboldGenerator = (*Generator)(nil)

// New parses every kobold_json_<lang>.grm found at the root of fsys.
// Grammars are parsed once, here, so that a broken grammar stops the
// service at startup instead of failing on the first request.
func New(fsys fs.FS) (*Generator, error) {
	names, err := fs.Glob(fsys, filePrefix+"*"+fileSuffix)
	if err != nil {
		return nil, err
	}
	g := &Generator{grammars: make(map[domain.Language]*pg.Grammar)}
	for _, name := range names {
		code := strings.TrimSuffix(strings.TrimPrefix(path.Base(name), filePrefix), fileSuffix)
		lang, err := domain.ParseLanguage(code)
		if err != nil || code == "" {
			continue // not a language file, e.g. kobold_json_test.grm
		}
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", domain.ErrGrammarUnavailable, err)
		}
		gr, err := pg.Parse(name, src)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", domain.ErrGrammarUnavailable, err)
		}
		g.grammars[lang] = gr
	}
	if _, ok := g.grammars[domain.DefaultLanguage]; !ok {
		return nil, fmt.Errorf("%w: no grammar for the default language %q", domain.ErrGrammarUnavailable, domain.DefaultLanguage)
	}
	return g, nil
}

// Languages returns the languages that have a grammar.
func (g *Generator) Languages() []domain.Language {
	out := make([]domain.Language, 0, len(g.grammars))
	for l := range g.grammars {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Supports implements ports.KoboldGenerator.
func (g *Generator) Supports(lang domain.Language) bool {
	_, ok := g.grammars[lang]
	return ok
}

// Generate implements ports.KoboldGenerator.
func (g *Generator) Generate(_ context.Context, lang domain.Language) (domain.Kobold, error) {
	gr, ok := g.grammars[lang]
	if !ok {
		return domain.Kobold{}, fmt.Errorf("%w: no grammar for %q", domain.ErrGrammarUnavailable, lang)
	}
	// A *pg.Grammar is immutable and safe to share, a *pg.Generator is not:
	// creating one per request is cheap and avoids any locking.
	text, err := gr.NewGenerator().Generate(pg.DefaultStart)
	if err != nil {
		return domain.Kobold{}, fmt.Errorf("%w: %v", domain.ErrMalformedOutput, err)
	}
	return decode(text)
}

// sheet is the JSON shape produced by the grammars. Keeping it here, and
// not as tags on domain.Kobold, means the domain does not care that the
// grammars happen to speak JSON.
type sheet struct {
	Name    *string `json:"KoboldName"`
	Surname *string `json:"KoboldSurname"`
	Origin  *string `json:"KoboldOrigin"`
	Color   *string `json:"KoboldColor"`
	Trait   *string `json:"SpecialTrait"`
	Kinship *string `json:"KoboldKinship"`
	Dish    *string `json:"KoboldDish"`
	Story   *string `json:"KoboldStory"`
	Job     *string `json:"KoboldJob"`
}

func decode(text string) (domain.Kobold, error) {
	var s sheet
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		return domain.Kobold{}, fmt.Errorf("%w: %v", domain.ErrMalformedOutput, err)
	}
	// Pointers let us tell a missing key (nil) from an empty value (""),
	// which is legitimate for the surname.
	fields := []*string{s.Name, s.Surname, s.Origin, s.Color, s.Trait, s.Kinship, s.Dish, s.Story, s.Job}
	for _, f := range fields {
		if f == nil {
			return domain.Kobold{}, fmt.Errorf("%w: missing field in %q", domain.ErrMalformedOutput, text)
		}
	}
	return domain.Kobold{
		Name: *s.Name, Surname: *s.Surname, Origin: *s.Origin, Color: *s.Color,
		Trait: *s.Trait, Kinship: *s.Kinship, Dish: *s.Dish, Story: *s.Story, Job: *s.Job,
	}, nil
}
