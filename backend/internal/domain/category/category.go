package category

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type Category struct {
	ID          shared.ID
	Slug        string
	Name        string
	Description string
	ImageURL    string
	IsActive    bool
	SortOrder   int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Subcategory struct {
	ID          shared.ID
	CategoryID  shared.ID
	Slug        string
	Name        string
	Description string
	ImageURL    string
	IsActive    bool
	SortOrder   int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Repository interface {
	ListActive(ctx context.Context) ([]*Category, error)
	GetByID(ctx context.Context, id shared.ID) (*Category, error)
	ListSubcategories(ctx context.Context, categoryID shared.ID) ([]*Subcategory, error)
	Create(ctx context.Context, c *Category) error
	CreateSubcategory(ctx context.Context, s *Subcategory) error
}
