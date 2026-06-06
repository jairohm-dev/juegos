package category

import (
	"context"

	"juegoimpostor.local/backend/internal/domain/category"
	"juegoimpostor.local/backend/internal/domain/shared"
)

type Service struct {
	repo category.Repository
}

func New(repo category.Repository) *Service { return &Service{repo: repo} }

type WithSubcategories struct {
	Category      *category.Category
	Subcategories []*category.Subcategory
}

func (s *Service) ListWithSubcategories(ctx context.Context) ([]*WithSubcategories, error) {
	cats, err := s.repo.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*WithSubcategories, 0, len(cats))
	for _, c := range cats {
		subs, err := s.repo.ListSubcategories(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, &WithSubcategories{Category: c, Subcategories: subs})
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id shared.ID) (*category.Category, error) {
	return s.repo.GetByID(ctx, id)
}
