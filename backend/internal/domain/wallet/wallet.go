package wallet

import (
	"context"
	"time"

	"juegoimpostor.local/backend/internal/domain/shared"
)

type TxType string

const (
	TxDeposit    TxType = "deposit"
	TxWithdrawal TxType = "withdrawal"
	TxBetHold    TxType = "bet_hold"
	TxBetRelease TxType = "bet_release"
	TxBetWin     TxType = "bet_win"
	TxBetLoss    TxType = "bet_loss"
	TxHouseFee   TxType = "house_fee"
	TxRefund     TxType = "refund"
	TxBonus      TxType = "bonus"
)

type Transaction struct {
	ID            shared.ID
	UserID        shared.ID
	Type          TxType
	Amount        float64
	Currency      string
	BalanceAfter  float64
	ReferenceKind string
	ReferenceID   *shared.ID
	Metadata      map[string]any
	CreatedAt     time.Time
}

type Repository interface {
	// ApplyTx ejecuta una transacción atómica:
	//   1) Lee el saldo del usuario con SELECT ... FOR UPDATE
	//   2) Valida fondos si la cantidad es negativa
	//   3) Actualiza el saldo
	//   4) Inserta la fila de wallet_transactions
	// Devuelve la fila persistida o un error de dominio (insufficient_funds, etc).
	ApplyTx(ctx context.Context, t *Transaction) (*Transaction, error)

	ListByUser(ctx context.Context, userID shared.ID, limit, offset int) ([]*Transaction, error)
}
