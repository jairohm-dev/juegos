package word

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type Word struct {
	ID             shared.ID
	SubcategoryID  shared.ID
	Text           string
	FirstLetter    string
	LetterCount    int
	IsActive       bool
	CreatedAt      time.Time
}

// Pick es el resultado de elegir una palabra al azar entre categorías:
// además del Word incluye los nombres de categoría/subcategoría para que el
// frontend pueda mostrarlos como pista al impostor sin pedirlos aparte.
type Pick struct {
	Word            *Word
	CategoryID      shared.ID
	CategoryName    string
	SubcategoryID   shared.ID
	SubcategoryName string
}

type Repository interface {
	PickRandomFromCategories(ctx context.Context, categoryIDs []shared.ID) (*Pick, error)
	CreateBulk(ctx context.Context, words []*Word) error
	// ListHints devuelve las pistas específicas de la palabra ordenadas por
	// sort_order. El game service elige aleatoriamente N de éstas para
	// mostrárselas al impostor al iniciar la ronda.
	ListHints(ctx context.Context, wordID shared.ID) ([]string, error)
}
