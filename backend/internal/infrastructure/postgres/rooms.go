package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/room"
	"juegoimpostor.local/backend/internal/domain/shared"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type RoomRepo struct{ db *pgxpool.Pool }

func NewRoomRepo(db *pgxpool.Pool) *RoomRepo { return &RoomRepo{db: db} }

func (r *RoomRepo) Create(ctx context.Context, rm *room.Room) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "begin tx", err)
	}
	defer tx.Rollback(ctx)

	const insertRoom = `
		INSERT INTO rooms (
		    id, code, owner_id, original_owner_id, name, status,
		    max_players, impostors_count, discussion_rounds,
		    hint_show_category, hint_show_first_letter, hint_show_letter_count,
		    hint_show_word_hints,
		    visibility, private_mode, pin_hash, invite_link_token,
		    is_betting, bet_amount, bet_currency
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
	`
	var privateMode any
	if rm.PrivateMode != nil {
		privateMode = string(*rm.PrivateMode)
	}
	var pinHash any
	if rm.PinHash != nil {
		pinHash = *rm.PinHash
	}
	dr := rm.DiscussionRounds
	if dr < 1 { dr = 2 }
	if dr > 5 { dr = 5 }
	// Si el caller no setió OriginalOwnerID, usar OwnerID (creación inicial).
	origOwner := rm.OriginalOwnerID
	if origOwner == (shared.ID{}) {
		origOwner = rm.OwnerID
	}
	_, err = tx.Exec(ctx, insertRoom,
		rm.ID, rm.Code, rm.OwnerID, origOwner, rm.Name, string(rm.Status),
		rm.MaxPlayers, rm.ImpostorsCount, dr,
		rm.Hint.ShowCategory, rm.Hint.ShowFirstLetter, rm.Hint.ShowLetterCount,
		rm.Hint.ShowWordHints,
		string(rm.Visibility), privateMode, pinHash, rm.InviteLinkToken,
		rm.IsBetting, rm.BetAmount, rm.BetCurrency,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return apperr.Conflict("room code or invite token collision, retry")
		}
		if isCheckViolation(err) {
			return apperr.Invalid("room configuration violates DB constraints")
		}
		return apperr.Wrap(apperr.CodeInternal, "insert room", err)
	}

	for _, catID := range rm.CategoryIDs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO room_categories (room_id, category_id) VALUES ($1,$2)`,
			rm.ID, catID); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "link category", err)
		}
	}
	return tx.Commit(ctx)
}

func (r *RoomRepo) GetByID(ctx context.Context, id shared.ID) (*room.Room, error) {
	return r.queryOne(ctx, `WHERE id = $1`, id)
}

func (r *RoomRepo) GetByCode(ctx context.Context, code string) (*room.Room, error) {
	return r.queryOne(ctx, `WHERE code = $1`, code)
}

func (r *RoomRepo) GetByInviteToken(ctx context.Context, token string) (*room.Room, error) {
	return r.queryOne(ctx, `WHERE invite_link_token = $1`, token)
}

func (r *RoomRepo) queryOne(ctx context.Context, where string, arg any) (*room.Room, error) {
	q := `
		SELECT id, code, owner_id, original_owner_id, name, status,
		       max_players, impostors_count, discussion_rounds,
		       hint_show_category, hint_show_first_letter, hint_show_letter_count,
		       hint_show_word_hints,
		       visibility, private_mode, pin_hash, invite_link_token,
		       is_betting, bet_amount, bet_currency,
		       created_at, updated_at, started_at, finished_at
		FROM rooms ` + where
	rm := &room.Room{}
	var status, visibility string
	var privateMode *string
	err := r.db.QueryRow(ctx, q, arg).Scan(
		&rm.ID, &rm.Code, &rm.OwnerID, &rm.OriginalOwnerID, &rm.Name, &status,
		&rm.MaxPlayers, &rm.ImpostorsCount, &rm.DiscussionRounds,
		&rm.Hint.ShowCategory, &rm.Hint.ShowFirstLetter, &rm.Hint.ShowLetterCount,
		&rm.Hint.ShowWordHints,
		&visibility, &privateMode, &rm.PinHash, &rm.InviteLinkToken,
		&rm.IsBetting, &rm.BetAmount, &rm.BetCurrency,
		&rm.CreatedAt, &rm.UpdatedAt, &rm.StartedAt, &rm.FinishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("room not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load room", err)
	}
	rm.Status = room.Status(status)
	rm.Visibility = room.Visibility(visibility)
	if privateMode != nil {
		pm := room.PrivateMode(*privateMode)
		rm.PrivateMode = &pm
	}

	rows, err := r.db.Query(ctx,
		`SELECT category_id FROM room_categories WHERE room_id = $1`, rm.ID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "load room categories", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id shared.ID
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan category id", err)
		}
		rm.CategoryIDs = append(rm.CategoryIDs, id)
	}
	return rm, nil
}

func (r *RoomRepo) UpdateStatus(ctx context.Context, id shared.ID, status room.Status) error {
	_, err := r.db.Exec(ctx, `UPDATE rooms SET status = $2 WHERE id = $1`, id, string(status))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update room status", err)
	}
	return nil
}

func (r *RoomRepo) UpdateAfterStart(ctx context.Context, id shared.ID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE rooms SET status = 'in_progress', started_at = NOW() WHERE id = $1`, id)
	return err
}

// UpdateAfterFinish — se llama cuando una ronda termina. La SALA vuelve a
// lobby (las rondas son independientes y pueden repetirse). finished_at se
// actualiza para llevar registro de la última ronda jugada.
//
// Si quisieras "cerrar" la sala definitivamente al terminar la ronda, usá
// UpdateStatus(..., StatusFinished) explícito.
func (r *RoomRepo) UpdateAfterFinish(ctx context.Context, id shared.ID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE rooms SET status = 'lobby', finished_at = NOW() WHERE id = $1`, id)
	return err
}

func (r *RoomRepo) TransferOwnership(ctx context.Context, id, newOwnerID shared.ID) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE rooms SET owner_id = $2 WHERE id = $1`, id, newOwnerID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "transfer ownership", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("room not found")
	}
	return nil
}

// UpdateConfig actualiza columnas configurables de una sala y, atómicamente,
// reemplaza las categorías si rm.CategoryIDs tiene elementos.
func (r *RoomRepo) UpdateConfig(ctx context.Context, rm *room.Room) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "begin update tx", err)
	}
	defer tx.Rollback(ctx)

	var privateMode any
	if rm.PrivateMode != nil { privateMode = string(*rm.PrivateMode) }
	var pinHash any
	if rm.PinHash != nil { pinHash = *rm.PinHash }

	const q = `
		UPDATE rooms SET
		    name = $2,
		    max_players = $3,
		    impostors_count = $4,
		    discussion_rounds = $5,
		    hint_show_category = $6,
		    hint_show_first_letter = $7,
		    hint_show_letter_count = $8,
		    hint_show_word_hints = $9,
		    visibility = $10,
		    private_mode = $11,
		    pin_hash = $12,
		    is_betting = $13,
		    bet_amount = $14,
		    bet_currency = $15
		WHERE id = $1
	`
	tag, err := tx.Exec(ctx, q,
		rm.ID, rm.Name, rm.MaxPlayers, rm.ImpostorsCount, rm.DiscussionRounds,
		rm.Hint.ShowCategory, rm.Hint.ShowFirstLetter, rm.Hint.ShowLetterCount,
		rm.Hint.ShowWordHints,
		string(rm.Visibility), privateMode, pinHash,
		rm.IsBetting, rm.BetAmount, rm.BetCurrency,
	)
	if err != nil {
		if isCheckViolation(err) {
			return apperr.Invalid("room configuration violates DB constraints")
		}
		return apperr.Wrap(apperr.CodeInternal, "update room config", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("room not found")
	}

	if len(rm.CategoryIDs) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM room_categories WHERE room_id = $1`, rm.ID); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "clear room categories", err)
		}
		for _, catID := range rm.CategoryIDs {
			if _, err := tx.Exec(ctx,
				`INSERT INTO room_categories (room_id, category_id) VALUES ($1,$2)`,
				rm.ID, catID); err != nil {
				return apperr.Wrap(apperr.CodeInternal, "link category", err)
			}
		}
	}
	return tx.Commit(ctx)
}

func (r *RoomRepo) ListPublicLobbies(ctx context.Context, limit, offset int) ([]*room.Room, error) {
	const q = `
		SELECT id, code, owner_id, original_owner_id, name, status,
		       max_players, impostors_count, discussion_rounds,
		       hint_show_category, hint_show_first_letter, hint_show_letter_count,
		       hint_show_word_hints,
		       visibility, private_mode, pin_hash, invite_link_token,
		       is_betting, bet_amount, bet_currency,
		       created_at, updated_at, started_at, finished_at
		FROM rooms
		WHERE status IN ('lobby', 'in_progress', 'voting')
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`
	rows, err := r.db.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list lobbies", err)
	}
	defer rows.Close()
	out := []*room.Room{}
	for rows.Next() {
		rm := &room.Room{}
		var status, visibility string
		var privateMode *string
		if err := rows.Scan(
			&rm.ID, &rm.Code, &rm.OwnerID, &rm.OriginalOwnerID, &rm.Name, &status,
			&rm.MaxPlayers, &rm.ImpostorsCount, &rm.DiscussionRounds,
			&rm.Hint.ShowCategory, &rm.Hint.ShowFirstLetter, &rm.Hint.ShowLetterCount,
		&rm.Hint.ShowWordHints,
			&visibility, &privateMode, &rm.PinHash, &rm.InviteLinkToken,
			&rm.IsBetting, &rm.BetAmount, &rm.BetCurrency,
			&rm.CreatedAt, &rm.UpdatedAt, &rm.StartedAt, &rm.FinishedAt,
		); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan room", err)
		}
		rm.Status = room.Status(status)
		rm.Visibility = room.Visibility(visibility)
		if privateMode != nil {
			pm := room.PrivateMode(*privateMode)
			rm.PrivateMode = &pm
		}
		out = append(out, rm)
	}
	return out, rows.Err()
}

func (r *RoomRepo) AddMember(ctx context.Context, m *room.Member) error {
	const q = `
		INSERT INTO room_members (id, room_id, user_id, status)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (room_id, user_id) DO UPDATE SET status = EXCLUDED.status, left_at = NULL
	`
	_, err := r.db.Exec(ctx, q, m.ID, m.RoomID, m.UserID, string(m.Status))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "add member", err)
	}
	return nil
}

func (r *RoomRepo) GetMember(ctx context.Context, roomID, userID shared.ID) (*room.Member, error) {
	const q = `
		SELECT id, room_id, user_id, status, joined_at, approved_at, left_at
		FROM room_members WHERE room_id = $1 AND user_id = $2
	`
	m := &room.Member{}
	var status string
	err := r.db.QueryRow(ctx, q, roomID, userID).Scan(
		&m.ID, &m.RoomID, &m.UserID, &status, &m.JoinedAt, &m.ApprovedAt, &m.LeftAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("member not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "load member", err)
	}
	m.Status = room.MemberStatus(status)
	return m, nil
}

func (r *RoomRepo) UpdateMemberStatus(ctx context.Context, roomID, userID shared.ID, status room.MemberStatus) error {
	var q string
	switch status {
	case room.MemberApproved:
		q = `UPDATE room_members SET status = $3, approved_at = NOW() WHERE room_id = $1 AND user_id = $2`
	case room.MemberLeft, room.MemberKicked, room.MemberRejected:
		q = `UPDATE room_members SET status = $3, left_at = NOW() WHERE room_id = $1 AND user_id = $2`
	default:
		q = `UPDATE room_members SET status = $3 WHERE room_id = $1 AND user_id = $2`
	}
	tag, err := r.db.Exec(ctx, q, roomID, userID, string(status))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update member status", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("member not found")
	}
	return nil
}

func (r *RoomRepo) ListMembers(ctx context.Context, roomID shared.ID) ([]*room.Member, error) {
	const q = `
		SELECT rm.id, rm.room_id, rm.user_id, rm.status, rm.joined_at, rm.approved_at, rm.left_at,
		       u.name, u.avatar_char, u.avatar_bg, u.avatar_color
		FROM room_members rm
		JOIN users u ON u.id = rm.user_id
		WHERE rm.room_id = $1
		ORDER BY rm.joined_at
	`
	rows, err := r.db.Query(ctx, q, roomID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list members", err)
	}
	defer rows.Close()
	out := []*room.Member{}
	for rows.Next() {
		m := &room.Member{}
		var status string
		if err := rows.Scan(&m.ID, &m.RoomID, &m.UserID, &status,
			&m.JoinedAt, &m.ApprovedAt, &m.LeftAt,
			&m.UserName, &m.UserAvatarChar, &m.UserAvatarBg, &m.UserAvatarColor); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan member", err)
		}
		m.Status = room.MemberStatus(status)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *RoomRepo) CountActiveMembers(ctx context.Context, roomID shared.ID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM room_members
		 WHERE room_id = $1 AND status IN ('approved','playing')`, roomID).Scan(&n)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeInternal, "count members", err)
	}
	return n, nil
}

// PromoteSpectatorsToApproved se llama cuando la sala vuelve a `lobby` tras
// terminar una ronda. Los espectadores que se quedaron fuera de la ronda
// vuelven a ser jugadores aprobados para la siguiente.
//
// Si tenían approved_at viejo lo mantenemos para no romper joined_at ordering.
func (r *RoomRepo) PromoteSpectatorsToApproved(ctx context.Context, roomID shared.ID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE room_members SET status = 'approved'
		 WHERE room_id = $1 AND status = 'spectator'`, roomID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "promote spectators", err)
	}
	return nil
}

// IncrementDiscussionRounds suma `delta` al total de rondas de discusión de la
// sala. Se usa cuando los jugadores aprueban una extensión al final.
// No valida un máximo a nivel de SQL — eso es responsabilidad del caller.
func (r *RoomRepo) IncrementDiscussionRounds(ctx context.Context, roomID shared.ID, delta int) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE rooms SET discussion_rounds = discussion_rounds + $2 WHERE id = $1`,
		roomID, delta)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "increment discussion rounds", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("room not found")
	}
	return nil
}

// CountPresentMembers cuenta TODOS los miembros visibles en la sala:
// approved, playing y spectator. Para validación de cupo usa CountActiveMembers
// (sin spectators). Esta versión sirve para mostrar "3/8" en la home, donde el
// espectador SÍ cuenta como "alguien dentro".
func (r *RoomRepo) CountPresentMembers(ctx context.Context, roomID shared.ID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM room_members
		 WHERE room_id = $1 AND status IN ('approved','playing','spectator')`, roomID).Scan(&n)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeInternal, "count present", err)
	}
	return n, nil
}

// ListActiveRoomsForUser devuelve los IDs de las salas donde el usuario tiene
// membership "vivo" (aprobado/jugando/spectator/pendiente). Excluye salas
// canceladas.
func (r *RoomRepo) ListActiveRoomsForUser(ctx context.Context, userID shared.ID) ([]shared.ID, error) {
	const q = `
		SELECT rm.room_id
		FROM room_members rm
		JOIN rooms r ON r.id = rm.room_id
		WHERE rm.user_id = $1
		  AND rm.status IN ('approved','playing','spectator','pending')
		  AND r.status != 'cancelled'
	`
	rows, err := r.db.Query(ctx, q, userID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list active rooms", err)
	}
	defer rows.Close()
	out := []shared.ID{}
	for rows.Next() {
		var id shared.ID
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan room id", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
