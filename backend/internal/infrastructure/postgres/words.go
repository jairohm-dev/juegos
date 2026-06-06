package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/word"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type WordRepo struct{ db *pgxpool.Pool }

func NewWordRepo(db *pgxpool.Pool) *WordRepo { return &WordRepo{db: db} }

// PickRandomFromCategories elige UNA palabra al azar entre las categorías
// permitidas y devuelve toda la info ya hidratada (categoría + subcategoría).
func (r *WordRepo) PickRandomFromCategories(ctx context.Context, categoryIDs []shared.ID) (*word.Pick, error) {
	if len(categoryIDs) == 0 {
		return nil, apperr.Invalid("no categories provided")
	}
	const q = `
		SELECT w.id, w.subcategory_id, w.text, w.first_letter, w.letter_count,
		       w.is_active, w.created_at,
		       s.category_id, c.name AS category_name, s.name AS subcategory_name
		FROM words w
		JOIN subcategories s ON s.id = w.subcategory_id
		JOIN categories    c ON c.id = s.category_id
		WHERE s.category_id = ANY($1) AND w.is_active = TRUE AND s.is_active = TRUE
		ORDER BY random()
		LIMIT 1
	`
	w := &word.Word{}
	pick := &word.Pick{Word: w}
	err := r.db.QueryRow(ctx, q, categoryIDs).Scan(
		&w.ID, &w.SubcategoryID, &w.Text, &w.FirstLetter, &w.LetterCount,
		&w.IsActive, &w.CreatedAt,
		&pick.CategoryID, &pick.CategoryName, &pick.SubcategoryName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("no words available for selected categories")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "pick random word", err)
	}
	pick.SubcategoryID = w.SubcategoryID
	return pick, nil
}

// ListHints devuelve las pistas asociadas a la palabra, ordenadas por
// sort_order. Sin filtro adicional — el game service decide cuántas mostrar.
func (r *WordRepo) ListHints(ctx context.Context, wordID shared.ID) ([]string, error) {
	const q = `
		SELECT text FROM word_hints
		WHERE word_id = $1
		ORDER BY sort_order, created_at
	`
	rows, err := r.db.Query(ctx, q, wordID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list word hints", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan hint", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *WordRepo) CreateBulk(ctx context.Context, words []*word.Word) error {
	if len(words) == 0 {
		return nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "begin tx", err)
	}
	defer tx.Rollback(ctx)

	const q = `
		INSERT INTO words (id, subcategory_id, text, first_letter, letter_count, is_active)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (subcategory_id, text) DO NOTHING
	`
	for _, w := range words {
		if _, err := tx.Exec(ctx, q, w.ID, w.SubcategoryID, w.Text, w.FirstLetter,
			w.LetterCount, w.IsActive); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "insert word", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "commit words", err)
	}
	return nil
}
