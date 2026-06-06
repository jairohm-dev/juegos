package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/game"
	"juegoimpostor.local/backend/internal/domain/shared"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type GameRepo struct{ db *pgxpool.Pool }

func NewGameRepo(db *pgxpool.Pool) *GameRepo { return &GameRepo{db: db} }

func (r *GameRepo) CreateRound(ctx context.Context, rd *game.Round) error {
	const q = `
		INSERT INTO rounds (id, room_id, round_number, category_id, subcategory_id, word_id)
		VALUES ($1,$2,$3,$4,$5,$6)
	`
	_, err := r.db.Exec(ctx, q, rd.ID, rd.RoomID, rd.RoundNumber,
		rd.CategoryID, rd.SubcategoryID, rd.WordID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "create round", err)
	}
	return nil
}

func (r *GameRepo) GetRound(ctx context.Context, id shared.ID) (*game.Round, error) {
	const q = `
		SELECT id, room_id, round_number, category_id, subcategory_id, word_id,
		       started_at, voting_started_at, finished_at, impostors_won,
		       current_turn_user_id, current_discussion_round, turn_order
		FROM rounds WHERE id = $1
	`
	rd := &game.Round{}
	err := r.db.QueryRow(ctx, q, id).Scan(&rd.ID, &rd.RoomID, &rd.RoundNumber,
		&rd.CategoryID, &rd.SubcategoryID, &rd.WordID,
		&rd.StartedAt, &rd.VotingStartedAt, &rd.FinishedAt, &rd.ImpostorsWon,
		&rd.CurrentTurnUserID, &rd.CurrentDiscussionRound, &rd.TurnOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("round not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load round", err)
	}
	return rd, nil
}

func (r *GameRepo) LastRoundInRoom(ctx context.Context, roomID shared.ID) (*game.Round, error) {
	const q = `
		SELECT id, room_id, round_number, category_id, subcategory_id, word_id,
		       started_at, voting_started_at, finished_at, impostors_won,
		       current_turn_user_id, current_discussion_round, turn_order
		FROM rounds
		WHERE room_id = $1
		ORDER BY round_number DESC
		LIMIT 1
	`
	rd := &game.Round{}
	err := r.db.QueryRow(ctx, q, roomID).Scan(&rd.ID, &rd.RoomID, &rd.RoundNumber,
		&rd.CategoryID, &rd.SubcategoryID, &rd.WordID,
		&rd.StartedAt, &rd.VotingStartedAt, &rd.FinishedAt, &rd.ImpostorsWon,
		&rd.CurrentTurnUserID, &rd.CurrentDiscussionRound, &rd.TurnOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("no rounds yet")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load last round", err)
	}
	return rd, nil
}

func (r *GameRepo) SetTurnOrder(ctx context.Context, roundID shared.ID, order []shared.ID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE rounds SET turn_order = $2, current_turn_user_id = $3, current_discussion_round = 1
		 WHERE id = $1`,
		roundID, order, firstOf(order))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "set turn order", err)
	}
	return nil
}

func (r *GameRepo) AdvanceTurn(ctx context.Context, roundID shared.ID, nextUserID shared.ID, nextDiscussionRound int) error {
	_, err := r.db.Exec(ctx,
		`UPDATE rounds SET current_turn_user_id = $2, current_discussion_round = $3 WHERE id = $1`,
		roundID, nextUserID, nextDiscussionRound)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "advance turn", err)
	}
	return nil
}

func (r *GameRepo) SaveMessage(ctx context.Context, m *game.Message) error {
	const q = `
		INSERT INTO round_messages (id, round_id, user_id, discussion_round, content)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING created_at
	`
	if m.ID == (shared.ID{}) {
		m.ID = shared.NewID()
	}
	err := r.db.QueryRow(ctx, q, m.ID, m.RoundID, m.UserID, m.DiscussionRound, m.Content).
		Scan(&m.CreatedAt)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "save message", err)
	}
	return nil
}

func (r *GameRepo) ListMessages(ctx context.Context, roundID shared.ID) ([]*game.Message, error) {
	const q = `
		SELECT rm.id, rm.round_id, rm.user_id, rm.discussion_round, rm.content, rm.created_at,
		       u.name, u.avatar_char, u.avatar_bg, u.avatar_color
		FROM round_messages rm
		JOIN users u ON u.id = rm.user_id
		WHERE rm.round_id = $1
		ORDER BY rm.created_at
	`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list messages", err)
	}
	defer rows.Close()
	out := []*game.Message{}
	for rows.Next() {
		m := &game.Message{}
		if err := rows.Scan(&m.ID, &m.RoundID, &m.UserID, &m.DiscussionRound, &m.Content, &m.CreatedAt,
			&m.UserName, &m.UserAvatarChar, &m.UserAvatarBg, &m.UserAvatarColor); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan message", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func firstOf(s []shared.ID) any {
	if len(s) == 0 {
		return nil
	}
	return s[0]
}

func (r *GameRepo) StartVoting(ctx context.Context, roundID shared.ID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE rounds SET voting_started_at = NOW() WHERE id = $1 AND voting_started_at IS NULL`,
		roundID)
	return err
}

func (r *GameRepo) FinishRound(ctx context.Context, roundID shared.ID, impostorsWon bool) error {
	_, err := r.db.Exec(ctx,
		`UPDATE rounds SET finished_at = NOW(), impostors_won = $2 WHERE id = $1`,
		roundID, impostorsWon)
	return err
}

func (r *GameRepo) NextRoundNumber(ctx context.Context, roomID shared.ID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COALESCE(MAX(round_number),0) + 1 FROM rounds WHERE room_id = $1`,
		roomID).Scan(&n)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeInternal, "next round number", err)
	}
	return n, nil
}

func (r *GameRepo) SaveAssignments(ctx context.Context, assignments []*game.Assignment) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "begin tx", err)
	}
	defer tx.Rollback(ctx)
	for _, a := range assignments {
		if _, err := tx.Exec(ctx,
			`INSERT INTO round_assignments (round_id, user_id, role) VALUES ($1,$2,$3)`,
			a.RoundID, a.UserID, string(a.Role)); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "save assignment", err)
		}
	}
	return tx.Commit(ctx)
}

func (r *GameRepo) GetAssignments(ctx context.Context, roundID shared.ID) ([]*game.Assignment, error) {
	const q = `SELECT round_id, user_id, role FROM round_assignments WHERE round_id = $1`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list assignments", err)
	}
	defer rows.Close()
	out := []*game.Assignment{}
	for rows.Next() {
		a := &game.Assignment{}
		var role string
		if err := rows.Scan(&a.RoundID, &a.UserID, &role); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan assignment", err)
		}
		a.Role = game.RoleInRound(role)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *GameRepo) CastVote(ctx context.Context, v *game.Vote) error {
	const q = `
		INSERT INTO round_votes (round_id, voter_id, target_id)
		VALUES ($1,$2,$3)
		ON CONFLICT (round_id, voter_id) DO UPDATE SET target_id = EXCLUDED.target_id, voted_at = NOW()
	`
	_, err := r.db.Exec(ctx, q, v.RoundID, v.VoterID, v.TargetID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "cast vote", err)
	}
	return nil
}

func (r *GameRepo) CountVotesByTarget(ctx context.Context, roundID shared.ID) (map[shared.ID]int, error) {
	const q = `SELECT target_id, COUNT(*) FROM round_votes WHERE round_id = $1 GROUP BY target_id`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "count votes", err)
	}
	defer rows.Close()
	out := map[shared.ID]int{}
	for rows.Next() {
		var id shared.ID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan vote count", err)
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (r *GameRepo) ListVotes(ctx context.Context, roundID shared.ID) ([]*game.Vote, error) {
	const q = `SELECT round_id, voter_id, target_id FROM round_votes WHERE round_id = $1`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list votes", err)
	}
	defer rows.Close()
	out := []*game.Vote{}
	for rows.Next() {
		v := &game.Vote{}
		if err := rows.Scan(&v.RoundID, &v.VoterID, &v.TargetID); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan vote", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *GameRepo) DeleteVote(ctx context.Context, roundID, voterID shared.ID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM round_votes WHERE round_id = $1 AND voter_id = $2`,
		roundID, voterID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "delete vote", err)
	}
	return nil
}

// ImpostorStatsForUser hace UN solo query agregado para sacar todas las
// métricas del jugador en Impostor. Sólo cuenta rondas terminadas.
func (r *GameRepo) ImpostorStatsForUser(ctx context.Context, userID shared.ID) (*game.ImpostorStats, error) {
	const q = `
		SELECT
		  COUNT(*)                                                                AS played,
		  COUNT(*) FILTER (WHERE ra.role = 'impostor')                            AS times_impostor,
		  COUNT(*) FILTER (WHERE ra.role = 'impostor' AND rd.impostors_won)       AS impostor_wins,
		  COUNT(*) FILTER (WHERE ra.role = 'crew' AND NOT rd.impostors_won)       AS crew_wins,
		  MIN(rd.finished_at)                                                     AS first_played,
		  MAX(rd.finished_at)                                                     AS last_played
		FROM round_assignments ra
		JOIN rounds rd ON rd.id = ra.round_id
		WHERE ra.user_id = $1 AND rd.finished_at IS NOT NULL
	`
	s := &game.ImpostorStats{}
	err := r.db.QueryRow(ctx, q, userID).Scan(
		&s.RoundsPlayed, &s.TimesImpostor, &s.ImpostorWins, &s.CrewWins,
		&s.FirstPlayedAt, &s.LastPlayedAt,
	)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "impostor stats", err)
	}
	return s, nil
}

// ListRoundsHistory devuelve las últimas N rondas FINALIZADAS de una sala
// con todo lo necesario para mostrar el historial: palabra, categoría,
// resultado, e impostor(es). Sólo rondas con finished_at IS NOT NULL.
//
// Hace 1 query principal (rondas + JOINs) + 1 query batch para impostores.
func (r *GameRepo) ListRoundsHistory(ctx context.Context, roomID shared.ID, limit int) ([]*game.RoundHistoryEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	const q = `
		SELECT rd.id, rd.round_number, rd.finished_at, rd.impostors_won,
		       w.text, c.name AS category_name
		FROM rounds rd
		JOIN words      w ON w.id = rd.word_id
		JOIN categories c ON c.id = rd.category_id
		WHERE rd.room_id = $1 AND rd.finished_at IS NOT NULL
		ORDER BY rd.round_number DESC
		LIMIT $2
	`
	rows, err := r.db.Query(ctx, q, roomID, limit)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list rounds history", err)
	}
	defer rows.Close()
	out := []*game.RoundHistoryEntry{}
	idxByRound := map[shared.ID]int{}
	for rows.Next() {
		e := &game.RoundHistoryEntry{}
		var finishedAt *time.Time
		var impostorsWon *bool
		if err := rows.Scan(&e.RoundID, &e.RoundNumber, &finishedAt, &impostorsWon,
			&e.Word, &e.CategoryName); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan round history", err)
		}
		if finishedAt != nil { e.FinishedAt = *finishedAt }
		if impostorsWon != nil { e.ImpostorsWon = *impostorsWon }
		idxByRound[e.RoundID] = len(out)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	// Trae impostores de todas las rondas de la página en una sola query.
	roundIDs := make([]shared.ID, 0, len(out))
	for _, e := range out {
		roundIDs = append(roundIDs, e.RoundID)
	}
	const qImp = `
		SELECT ra.round_id, u.id, u.name, u.avatar_char, u.avatar_bg, u.avatar_color
		FROM round_assignments ra
		JOIN users u ON u.id = ra.user_id
		WHERE ra.round_id = ANY($1) AND ra.role = 'impostor'
	`
	impRows, err := r.db.Query(ctx, qImp, roundIDs)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list impostors", err)
	}
	defer impRows.Close()
	for impRows.Next() {
		var roundID shared.ID
		var s game.ImpostorSummary
		if err := impRows.Scan(&roundID, &s.UserID, &s.UserName,
			&s.AvatarChar, &s.AvatarBg, &s.AvatarColor); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan impostor", err)
		}
		if i, ok := idxByRound[roundID]; ok {
			out[i].Impostors = append(out[i].Impostors, s)
		}
	}
	return out, impRows.Err()
}

func (r *GameRepo) PlaceBet(ctx context.Context, b *game.Bet) error {
	const q = `
		INSERT INTO bets (id, round_id, user_id, amount, currency, bet_on_impostor)
		VALUES ($1,$2,$3,$4,$5,$6)
	`
	_, err := r.db.Exec(ctx, q, b.ID, b.RoundID, b.UserID, b.Amount, b.Currency, b.BetOnImpostor)
	if err != nil {
		if isUniqueViolation(err) {
			return apperr.Conflict("bet already placed for this round")
		}
		return apperr.Wrap(apperr.CodeInternal, "place bet", err)
	}
	return nil
}

func (r *GameRepo) ListBetsByRound(ctx context.Context, roundID shared.ID) ([]*game.Bet, error) {
	const q = `
		SELECT id, round_id, user_id, amount, currency, bet_on_impostor, outcome, payout,
		       placed_at, settled_at
		FROM bets WHERE round_id = $1
	`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list bets", err)
	}
	defer rows.Close()
	out := []*game.Bet{}
	for rows.Next() {
		b := &game.Bet{}
		var outcome string
		if err := rows.Scan(&b.ID, &b.RoundID, &b.UserID, &b.Amount, &b.Currency,
			&b.BetOnImpostor, &outcome, &b.Payout, &b.PlacedAt, &b.SettledAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan bet", err)
		}
		b.Outcome = game.BetOutcome(outcome)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *GameRepo) SettleBet(ctx context.Context, betID shared.ID, outcome game.BetOutcome, payout float64) error {
	_, err := r.db.Exec(ctx,
		`UPDATE bets SET outcome = $2, payout = $3, settled_at = NOW() WHERE id = $1`,
		betID, string(outcome), payout)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "settle bet", err)
	}
	return nil
}
