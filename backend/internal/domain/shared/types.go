package shared

import (
	"github.com/google/uuid"
)

type ID = uuid.UUID

func NewID() ID { return uuid.New() }

func ParseID(s string) (ID, error) { return uuid.Parse(s) }

// Money en unidades menores no; usamos float decimal acotado a 2 dec en SQL.
// Para evitar problemas, tratamos el monto como float64 sólo en la capa de
// transporte y como string en serialización si hace falta precisión exacta.
type Money struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}
