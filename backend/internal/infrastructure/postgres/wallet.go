package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/wallet"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type WalletRepo struct{ db *pgxpool.Pool }

func NewWalletRepo(db *pgxpool.Pool) *WalletRepo { return &WalletRepo{db: db} }

// ApplyTx ejecuta la mutación de saldo y la inserción del ledger en una sola
// transacción con SELECT ... FOR UPDATE para evitar condiciones de carrera.
func (r *WalletRepo) ApplyTx(ctx context.Context, t *wallet.Transaction) (*wallet.Transaction, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "begin wallet tx", err)
	}
	defer tx.Rollback(ctx)

	var current float64
	var currency string
	err = tx.QueryRow(ctx,
		`SELECT balance, currency_code FROM users WHERE id = $1 FOR UPDATE`, t.UserID,
	).Scan(&current, &currency)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "lock user for wallet", err)
	}

	newBalance := current + t.Amount
	if newBalance < 0 {
		return nil, apperr.Insufficient("insufficient funds")
	}

	if _, err := tx.Exec(ctx,
		`UPDATE users SET balance = $2 WHERE id = $1`,
		t.UserID, newBalance); err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "update balance", err)
	}

	metaJSON, _ := json.Marshal(t.Metadata)
	if metaJSON == nil {
		metaJSON = []byte("{}")
	}

	var refID any
	if t.ReferenceID != nil {
		refID = *t.ReferenceID
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO wallet_transactions
		 (id, user_id, tx_type, amount, currency, balance_after, reference_kind, reference_id, metadata)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 RETURNING id, created_at`,
		t.ID, t.UserID, string(t.Type), t.Amount, currency, newBalance,
		nullStr(t.ReferenceKind), refID, metaJSON,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "insert wallet tx", err)
	}
	t.BalanceAfter = newBalance
	t.Currency = currency

	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "commit wallet tx", err)
	}
	return t, nil
}

func (r *WalletRepo) ListByUser(ctx context.Context, userID shared.ID, limit, offset int) ([]*wallet.Transaction, error) {
	if limit <= 0 {
		limit = 50
	}
	const q = `
		SELECT id, user_id, tx_type, amount, currency, balance_after,
		       COALESCE(reference_kind,''), reference_id, metadata, created_at
		FROM wallet_transactions
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.Query(ctx, q, userID, limit, offset)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list wallet txs", err)
	}
	defer rows.Close()

	out := []*wallet.Transaction{}
	for rows.Next() {
		t := &wallet.Transaction{}
		var txType string
		var meta []byte
		if err := rows.Scan(&t.ID, &t.UserID, &txType, &t.Amount, &t.Currency,
			&t.BalanceAfter, &t.ReferenceKind, &t.ReferenceID, &meta, &t.CreatedAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan wallet tx", err)
		}
		t.Type = wallet.TxType(txType)
		if len(meta) > 0 {
			_ = json.Unmarshal(meta, &t.Metadata)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
