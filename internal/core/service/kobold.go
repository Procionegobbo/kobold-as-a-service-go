// Package service implements the driving ports: the application logic.
package service

import (
	"context"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

// KoboldService implements ports.KoboldService on top of any
// ports.KoboldGenerator.
type KoboldService struct {
	gen ports.KoboldGenerator
}

// Compile time check that the interface is satisfied.
var _ ports.KoboldService = (*KoboldService)(nil)

// NewKoboldService wires the use case to a generator.
func NewKoboldService(gen ports.KoboldGenerator) *KoboldService {
	return &KoboldService{gen: gen}
}

// Generate implements ports.KoboldService.
func (s *KoboldService) Generate(ctx context.Context, language string) (domain.Kobold, domain.Language, error) {
	lang, err := domain.ParseLanguage(language)
	if err != nil {
		return domain.Kobold{}, "", err
	}
	if !s.gen.Supports(lang) {
		lang = domain.DefaultLanguage
	}
	k, err := s.gen.Generate(ctx, lang)
	if err != nil {
		return domain.Kobold{}, "", err
	}
	return k, lang, nil
}

// Languages implements ports.KoboldService.
func (s *KoboldService) Languages() []domain.Language { return s.gen.Languages() }
