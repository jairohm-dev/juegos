package wallet

import (
	"context"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/wallet"
)

type Service struct{ repo wallet.Repository }

func New(repo wallet.Repository) *Service { return &Service{repo: repo} }

func (s *Service) History(ctx context.Context, userID shared.ID, limit, offset int) ([]*wallet.Transaction, error) {
	return s.repo.ListByUser(ctx, userID, limit, offset)
}

func (s *Service) Deposit(ctx context.Context, userID shared.ID, amount float64, currency string) (*wallet.Transaction, error) {
	return s.repo.ApplyTx(ctx, &wallet.Transaction{
		ID:       shared.NewID(),
		UserID:   userID,
		Type:     wallet.TxDeposit,
		Amount:   amount,
		Currency: currency,
		Metadata: map[string]any{"source": "manual"},
	})
}
