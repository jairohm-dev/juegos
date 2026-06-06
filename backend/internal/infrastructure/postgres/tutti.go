package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/tutti"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
)

type TuttiRepo struct{ db *pgxpool.Pool }

func NewTuttiRepo(db *pgxpool.Pool) *TuttiRepo { return &TuttiRepo{db: db} }

// ===== ROOMS =====

func (r *TuttiRepo) CreateRoom(ctx context.Context, rm *tutti.Room) error {
	const q = `
		INSERT INTO tutti_rooms (
		    id, code, owner_id, original_owner_id, name,
		    status, max_players, total_rounds, current_round,
		    letter_mode, categories, visibility,
		    private_mode, pin_hash,
		    invite_link_token
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`
	var privateMode any
	if rm.PrivateMode != nil { privateMode = string(*rm.PrivateMode) }
	var pinHash any
	if rm.PinHash != nil { pinHash = *rm.PinHash }
	_, err := r.db.Exec(ctx, q,
		rm.ID, rm.Code, rm.OwnerID, rm.OriginalOwnerID, rm.Name,
		string(rm.Status), rm.MaxPlayers, rm.TotalRounds, rm.CurrentRound,
		string(rm.LetterMode), rm.Categories, string(rm.Visibility),
		privateMode, pinHash,
		rm.InviteLinkToken,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return apperr.Conflict("room code or invite token collision, retry")
		}
		return apperr.Wrap(apperr.CodeInternal, "create tutti room", err)
	}
	return nil
}

const tuttiRoomCols = `id, code, owner_id, original_owner_id, name,
	status, max_players, total_rounds, current_round,
	letter_mode, categories, visibility,
	private_mode, pin_hash,
	invite_link_token,
	created_at, updated_at`

func (r *TuttiRepo) scanRoom(row pgx.Row) (*tutti.Room, error) {
	rm := &tutti.Room{}
	var status, letterMode, visibility string
	var privateMode *string
	if err := row.Scan(
		&rm.ID, &rm.Code, &rm.OwnerID, &rm.OriginalOwnerID, &rm.Name,
		&status, &rm.MaxPlayers, &rm.TotalRounds, &rm.CurrentRound,
		&letterMode, &rm.Categories, &visibility,
		&privateMode, &rm.PinHash,
		&rm.InviteLinkToken,
		&rm.CreatedAt, &rm.UpdatedAt,
	); err != nil {
		return nil, err
	}
	rm.Status = tutti.Status(status)
	rm.LetterMode = tutti.LetterMode(letterMode)
	rm.Visibility = tutti.Visibility(visibility)
	if privateMode != nil {
		pm := tutti.PrivateMode(*privateMode)
		rm.PrivateMode = &pm
	}
	return rm, nil
}

func (r *TuttiRepo) GetRoom(ctx context.Context, id shared.ID) (*tutti.Room, error) {
	row := r.db.QueryRow(ctx, `SELECT `+tuttiRoomCols+` FROM tutti_rooms WHERE id = $1`, id)
	rm, err := r.scanRoom(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("tutti room not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "get tutti room", err)
	}
	return rm, nil
}

func (r *TuttiRepo) GetRoomByCode(ctx context.Context, code string) (*tutti.Room, error) {
	row := r.db.QueryRow(ctx, `SELECT `+tuttiRoomCols+` FROM tutti_rooms WHERE code = $1`, code)
	rm, err := r.scanRoom(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("tutti room not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "get tutti room by code", err)
	}
	return rm, nil
}

func (r *TuttiRepo) UpdateRoomStatus(ctx context.Context, roomID shared.ID, status tutti.Status) error {
	_, err := r.db.Exec(ctx, `UPDATE tutti_rooms SET status = $2 WHERE id = $1`, roomID, string(status))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update tutti room status", err)
	}
	return nil
}

func (r *TuttiRepo) UpdateRoomConfig(ctx context.Context, rm *tutti.Room) error {
	const q = `
		UPDATE tutti_rooms SET
		    name = $2,
		    max_players = $3,
		    total_rounds = $4,
		    letter_mode = $5,
		    categories = $6,
		    visibility = $7,
		    private_mode = $8,
		    pin_hash = $9
		WHERE id = $1
	`
	var privateMode any
	if rm.PrivateMode != nil { privateMode = string(*rm.PrivateMode) }
	var pinHash any
	if rm.PinHash != nil { pinHash = *rm.PinHash }
	tag, err := r.db.Exec(ctx, q,
		rm.ID, rm.Name, rm.MaxPlayers, rm.TotalRounds,
		string(rm.LetterMode), rm.Categories, string(rm.Visibility),
		privateMode, pinHash,
	)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update tutti room config", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("tutti room not found")
	}
	return nil
}

func (r *TuttiRepo) UpdateCurrentRound(ctx context.Context, roomID shared.ID, n int) error {
	_, err := r.db.Exec(ctx, `UPDATE tutti_rooms SET current_round = $2 WHERE id = $1`, roomID, n)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update current round", err)
	}
	return nil
}

func (r *TuttiRepo) TransferOwnership(ctx context.Context, roomID, newOwnerID shared.ID) error {
	tag, err := r.db.Exec(ctx, `UPDATE tutti_rooms SET owner_id = $2 WHERE id = $1`, roomID, newOwnerID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "tutti transfer", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("tutti room not found")
	}
	return nil
}

// ListPublicRooms — devuelve TODAS las salas activas (públicas y privadas).
// El frontend las separa en pestañas; las privadas no exponen pin_hash en la
// respuesta (scanRoom lo guarda en el campo no-exportado a JSON).
func (r *TuttiRepo) ListPublicRooms(ctx context.Context, limit, offset int) ([]*tutti.Room, error) {
	const q = `SELECT ` + tuttiRoomCols + ` FROM tutti_rooms
		WHERE status IN ('lobby','playing','voting','results')
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`
	rows, err := r.db.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list tutti public", err)
	}
	defer rows.Close()
	out := []*tutti.Room{}
	for rows.Next() {
		rm, err := r.scanRoom(rows)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan tutti room", err)
		}
		out = append(out, rm)
	}
	return out, rows.Err()
}

// ===== MEMBERS =====

func (r *TuttiRepo) AddMember(ctx context.Context, m *tutti.Member) error {
	const q = `
		INSERT INTO tutti_members (room_id, user_id, status)
		VALUES ($1,$2,$3)
		ON CONFLICT (room_id, user_id) DO UPDATE SET status = EXCLUDED.status, left_at = NULL
	`
	_, err := r.db.Exec(ctx, q, m.RoomID, m.UserID, string(m.Status))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "add tutti member", err)
	}
	return nil
}

func (r *TuttiRepo) GetMember(ctx context.Context, roomID, userID shared.ID) (*tutti.Member, error) {
	const q = `SELECT room_id, user_id, status, score, joined_at, left_at FROM tutti_members
		WHERE room_id = $1 AND user_id = $2`
	m := &tutti.Member{}
	var status string
	err := r.db.QueryRow(ctx, q, roomID, userID).Scan(
		&m.RoomID, &m.UserID, &status, &m.Score, &m.JoinedAt, &m.LeftAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("tutti member not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "get tutti member", err)
	}
	m.Status = tutti.MemberStatus(status)
	return m, nil
}

func (r *TuttiRepo) ListMembers(ctx context.Context, roomID shared.ID) ([]*tutti.Member, error) {
	const q = `
		SELECT tm.room_id, tm.user_id, tm.status, tm.score, tm.joined_at, tm.left_at,
		       u.name, u.avatar_char, u.avatar_bg, u.avatar_color
		FROM tutti_members tm
		JOIN users u ON u.id = tm.user_id
		WHERE tm.room_id = $1
		ORDER BY tm.joined_at
	`
	rows, err := r.db.Query(ctx, q, roomID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list tutti members", err)
	}
	defer rows.Close()
	out := []*tutti.Member{}
	for rows.Next() {
		m := &tutti.Member{}
		var status string
		if err := rows.Scan(
			&m.RoomID, &m.UserID, &status, &m.Score, &m.JoinedAt, &m.LeftAt,
			&m.UserName, &m.UserAvatarChar, &m.UserAvatarBg, &m.UserAvatarColor,
		); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan tutti member", err)
		}
		m.Status = tutti.MemberStatus(status)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *TuttiRepo) CountActiveMembers(ctx context.Context, roomID shared.ID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM tutti_members WHERE room_id = $1 AND status IN ('approved','playing')`,
		roomID).Scan(&n)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeInternal, "count tutti members", err)
	}
	return n, nil
}

func (r *TuttiRepo) UpdateMemberStatus(ctx context.Context, roomID, userID shared.ID, status tutti.MemberStatus) error {
	var q string
	switch status {
	case tutti.MemberLeft, tutti.MemberKicked:
		q = `UPDATE tutti_members SET status = $3, left_at = NOW() WHERE room_id = $1 AND user_id = $2`
	default:
		q = `UPDATE tutti_members SET status = $3 WHERE room_id = $1 AND user_id = $2`
	}
	_, err := r.db.Exec(ctx, q, roomID, userID, string(status))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "update tutti member status", err)
	}
	return nil
}

func (r *TuttiRepo) AddPointsToMember(ctx context.Context, roomID, userID shared.ID, delta int) error {
	_, err := r.db.Exec(ctx,
		`UPDATE tutti_members SET score = score + $3 WHERE room_id = $1 AND user_id = $2`,
		roomID, userID, delta)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "add points", err)
	}
	return nil
}

func (r *TuttiRepo) ResetMemberScores(ctx context.Context, roomID shared.ID) error {
	_, err := r.db.Exec(ctx, `UPDATE tutti_members SET score = 0 WHERE room_id = $1`, roomID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "reset scores", err)
	}
	return nil
}

// ===== ROUNDS =====

func (r *TuttiRepo) CreateRound(ctx context.Context, rd *tutti.Round) error {
	const q = `
		INSERT INTO tutti_rounds (id, room_id, round_number, letter)
		VALUES ($1,$2,$3,$4)
	`
	_, err := r.db.Exec(ctx, q, rd.ID, rd.RoomID, rd.RoundNumber, rd.Letter)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "create tutti round", err)
	}
	return nil
}

func (r *TuttiRepo) GetRound(ctx context.Context, id shared.ID) (*tutti.Round, error) {
	const q = `SELECT id, room_id, round_number, letter, started_at, stopped_at, stopped_by, finished_at
		FROM tutti_rounds WHERE id = $1`
	rd := &tutti.Round{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&rd.ID, &rd.RoomID, &rd.RoundNumber, &rd.Letter,
		&rd.StartedAt, &rd.StoppedAt, &rd.StoppedBy, &rd.FinishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("tutti round not found")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "get tutti round", err)
	}
	return rd, nil
}

func (r *TuttiRepo) GetCurrentRound(ctx context.Context, roomID shared.ID) (*tutti.Round, error) {
	const q = `SELECT id, room_id, round_number, letter, started_at, stopped_at, stopped_by, finished_at
		FROM tutti_rounds WHERE room_id = $1 ORDER BY round_number DESC LIMIT 1`
	rd := &tutti.Round{}
	err := r.db.QueryRow(ctx, q, roomID).Scan(
		&rd.ID, &rd.RoomID, &rd.RoundNumber, &rd.Letter,
		&rd.StartedAt, &rd.StoppedAt, &rd.StoppedBy, &rd.FinishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("no rounds yet")
		}
		return nil, apperr.Wrap(apperr.CodeInternal, "get current tutti round", err)
	}
	return rd, nil
}

func (r *TuttiRepo) SetRoundStopped(ctx context.Context, roundID, stoppedBy shared.ID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE tutti_rounds SET stopped_at = NOW(), stopped_by = $2
		 WHERE id = $1 AND stopped_at IS NULL`,
		roundID, stoppedBy)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "set round stopped", err)
	}
	return nil
}

func (r *TuttiRepo) SetRoundFinished(ctx context.Context, roundID shared.ID) error {
	_, err := r.db.Exec(ctx, `UPDATE tutti_rounds SET finished_at = NOW() WHERE id = $1`, roundID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "set round finished", err)
	}
	return nil
}

// ===== ANSWERS =====

func (r *TuttiRepo) UpsertAnswer(ctx context.Context, a *tutti.Answer) error {
	const q = `
		INSERT INTO tutti_answers (id, round_id, user_id, category, text)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (round_id, user_id, category)
		DO UPDATE SET text = EXCLUDED.text, submitted_at = NOW()
	`
	_, err := r.db.Exec(ctx, q, a.ID, a.RoundID, a.UserID, a.Category, a.Text)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "upsert tutti answer", err)
	}
	return nil
}

func (r *TuttiRepo) ListRoundAnswers(ctx context.Context, roundID shared.ID) ([]*tutti.Answer, error) {
	const q = `SELECT id, round_id, user_id, category, text, points, submitted_at
		FROM tutti_answers WHERE round_id = $1 ORDER BY category, user_id`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list tutti answers", err)
	}
	defer rows.Close()
	out := []*tutti.Answer{}
	for rows.Next() {
		a := &tutti.Answer{}
		if err := rows.Scan(&a.ID, &a.RoundID, &a.UserID, &a.Category, &a.Text, &a.Points, &a.SubmittedAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan answer", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *TuttiRepo) SetAnswerPoints(ctx context.Context, answerID shared.ID, points int) error {
	_, err := r.db.Exec(ctx, `UPDATE tutti_answers SET points = $2 WHERE id = $1`, answerID, points)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "set answer points", err)
	}
	return nil
}

// ===== VOTES =====

func (r *TuttiRepo) UpsertVote(ctx context.Context, v *tutti.Vote) error {
	const q = `
		INSERT INTO tutti_votes (answer_id, voter_id, approved)
		VALUES ($1,$2,$3)
		ON CONFLICT (answer_id, voter_id) DO UPDATE SET approved = EXCLUDED.approved, voted_at = NOW()
	`
	_, err := r.db.Exec(ctx, q, v.AnswerID, v.VoterID, v.Approved)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "upsert tutti vote", err)
	}
	return nil
}

func (r *TuttiRepo) ListRoundVotes(ctx context.Context, roundID shared.ID) ([]*tutti.Vote, error) {
	const q = `
		SELECT tv.answer_id, tv.voter_id, tv.approved
		FROM tutti_votes tv
		JOIN tutti_answers ta ON ta.id = tv.answer_id
		WHERE ta.round_id = $1
	`
	rows, err := r.db.Query(ctx, q, roundID)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "list tutti votes", err)
	}
	defer rows.Close()
	out := []*tutti.Vote{}
	for rows.Next() {
		v := &tutti.Vote{}
		if err := rows.Scan(&v.AnswerID, &v.VoterID, &v.Approved); err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "scan vote", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
