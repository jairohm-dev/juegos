package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/category"
	"juegoimpostor.local/backend/internal/domain/shared"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type CategoryRepo struct{ db *pgxpool.Pool }

func NewCategoryRepo(db *pgxpool.Pool) *CategoryRepo { return &CategoryRepo{db: db} }

func (r *CategoryRepo) ListActive(ctx context.Context) ([]*category.Category, error) {
	const q = `
		SELECT id, slug, name, COALESCE(description,''), image_url, is_active,
		       sort_order, created_at, updated_at
		FROM categories
		WHERE is_active = TRUE
		ORDER BY sort_order ASC, name ASC
	`
	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list categories", err)
	}
	defer rows.Close()

	out := []*category.Category{}
	for rows.Next() {
		c := &category.Category{}
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.ImageURL,
			&c.IsActive, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan category", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CategoryRepo) GetByID(ctx context.Context, id shared.ID) (*category.Category, error) {
	const q = `
		SELECT id, slug, name, COALESCE(description,''), image_url, is_active,
		       sort_order, created_at, updated_at
		FROM categories WHERE id = $1
	`
	c := &category.Category{}
	err := r.db.QueryRow(ctx, q, id).Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.ImageURL,
		&c.IsActive, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("category not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load category", err)
	}
	return c, nil
}

func (r *CategoryRepo) ListSubcategories(ctx context.Context, categoryID shared.ID) ([]*category.Subcategory, error) {
	const q = `
		SELECT id, category_id, slug, name, COALESCE(description,''), COALESCE(image_url,''),
		       is_active, sort_order, created_at, updated_at
		FROM subcategories
		WHERE category_id = $1 AND is_active = TRUE
		ORDER BY sort_order ASC, name ASC
	`
	rows, err := r.db.Query(ctx, q, categoryID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list subcategories", err)
	}
	defer rows.Close()

	out := []*category.Subcategory{}
	for rows.Next() {
		s := &category.Subcategory{}
		if err := rows.Scan(&s.ID, &s.CategoryID, &s.Slug, &s.Name, &s.Description,
			&s.ImageURL, &s.IsActive, &s.SortOrder, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan subcategory", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *CategoryRepo) Create(ctx context.Context, c *category.Category) error {
	const q = `
		INSERT INTO categories (id, slug, name, description, image_url, is_active, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`
	_, err := r.db.Exec(ctx, q, c.ID, c.Slug, c.Name, nullStr(c.Description),
		c.ImageURL, c.IsActive, c.SortOrder)
	if err != nil {
		if isUniqueViolation(err) {
			return apperr.Conflict("category slug already exists")
		}
		return apperr.Wrap(apperr.CodeInternal, "create category", err)
	}
	return nil
}

func (r *CategoryRepo) CreateSubcategory(ctx context.Context, s *category.Subcategory) error {
	const q = `
		INSERT INTO subcategories (id, category_id, slug, name, description, image_url,
		                           is_active, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`
	_, err := r.db.Exec(ctx, q, s.ID, s.CategoryID, s.Slug, s.Name, nullStr(s.Description),
		nullStr(s.ImageURL), s.IsActive, s.SortOrder)
	if err != nil {
		if isUniqueViolation(err) {
			return apperr.Conflict("subcategory slug already exists")
		}
		return apperr.Wrap(apperr.CodeInternal, "create subcategory", err)
	}
	return nil
}
