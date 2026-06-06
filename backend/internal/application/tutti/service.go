// Package tutti — application service del juego "Tutti Frutti" (STOP).
//
// El service expone las operaciones que el handler HTTP necesita. Mantiene la
// lógica de validación, scoring y transiciones de estado.
//
// Patrones reusados del paquete `room` (impostor):
//   - paths relativos para invite link
//   - GetMember / status enum
//   - presence callbacks similares (delegados en main.go)
//
// NO comparte data con `room` — sus tablas son `tutti_*`. Si el usuario está
// en una sala Impostor Y en una sala Tutti, son membresías independientes.
package tutti

import (
	"context"
	"fmt"
	"strings"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/tutti"
	"juegoimpostor.local/backend/internal/domain/user"
	"juegoimpostor.local/backend/internal/infrastructure/security"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/random"
)

// Letras válidas para juego en español (sin Ñ — pocas palabras, frustra).
// Se reparte aleatoriamente cuando letter_mode = "random".
const validLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// Default categorías cuando el admin no especifica nada al crear.
var DefaultCategories = []string{"País", "Nombre", "Color", "Fruta"}

// Min jugadores para iniciar (regla del juego).
const MinPlayers = 3

type Service struct {
	repo   tutti.Repository
	users  user.Repository
	hasher security.Hasher
}

func New(repo tutti.Repository, users user.Repository, hasher security.Hasher) *Service {
	return &Service{repo: repo, users: users, hasher: hasher}
}

// CreateInput — params para crear una sala.
type CreateInput struct {
	OwnerID     shared.ID
	Name        string
	MaxPlayers  int
	TotalRounds int
	LetterMode  tutti.LetterMode
	Categories  []string
	Visibility  tutti.Visibility
	// Sólo se respetan cuando Visibility == private.
	PrivateMode *tutti.PrivateMode
	Pin         *string // si PrivateMode == pin
}

type CreateOutput struct {
	Room       *tutti.Room
	InviteLink string
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*CreateOutput, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperr.Invalid("room name required")
	}
	if in.MaxPlayers < 3 || in.MaxPlayers > 25 {
		return nil, apperr.Invalid("max_players must be 3-25")
	}
	if in.TotalRounds < 1 || in.TotalRounds > 10 {
		return nil, apperr.Invalid("total_rounds must be 1-10")
	}
	cats := normalizeCategories(in.Categories)
	if len(cats) < 1 {
		return nil, apperr.Invalid("at least 1 category required")
	}
	if in.LetterMode == "" {
		in.LetterMode = tutti.LetterModeRandom
	}
	if in.Visibility == "" {
		in.Visibility = tutti.VisibilityPublic
	}

	// Validar privacy_mode + PIN sólo si la sala es privada.
	var privateMode *tutti.PrivateMode
	var pinHash *string
	if in.Visibility == tutti.VisibilityPrivate {
		if in.PrivateMode == nil {
			defMode := tutti.PrivateModeApproval
			in.PrivateMode = &defMode
		}
		if *in.PrivateMode != tutti.PrivateModePin && *in.PrivateMode != tutti.PrivateModeApproval {
			return nil, apperr.Invalid("invalid private_mode")
		}
		privateMode = in.PrivateMode
		if *privateMode == tutti.PrivateModePin {
			if in.Pin == nil || len(*in.Pin) < 4 || len(*in.Pin) > 8 {
				return nil, apperr.Invalid("pin must be 4-8 chars")
			}
			h, err := s.hasher.Hash(*in.Pin)
			if err != nil {
				return nil, apperr.Wrap(apperr.CodeInternal, "hash pin", err)
			}
			pinHash = &h
		}
	}

	code, err := random.RoomCode(6)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "code", err)
	}
	token, err := random.URLToken(24)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "token", err)
	}

	r := &tutti.Room{
		ID:               shared.NewID(),
		Code:             code,
		OwnerID:          in.OwnerID,
		OriginalOwnerID:  in.OwnerID,
		Name:             strings.TrimSpace(in.Name),
		Status:           tutti.StatusLobby,
		MaxPlayers:       in.MaxPlayers,
		TotalRounds:      in.TotalRounds,
		CurrentRound:     0,
		LetterMode:       in.LetterMode,
		Categories:       cats,
		Visibility:       in.Visibility,
		PrivateMode:      privateMode,
		PinHash:          pinHash,
		InviteLinkToken:  token,
	}
	if err := s.repo.CreateRoom(ctx, r); err != nil {
		return nil, err
	}
	// El owner es el primer miembro aprobado.
	if err := s.repo.AddMember(ctx, &tutti.Member{
		RoomID: r.ID, UserID: in.OwnerID, Status: tutti.MemberApproved,
	}); err != nil {
		return nil, err
	}
	return &CreateOutput{Room: r, InviteLink: "/r/" + r.Code}, nil
}

// JoinInput — entrar a una sala con código.
type JoinInput struct {
	UserID shared.ID
	Code   string
	// Sólo se usa para salas privadas modo PIN.
	Pin    string
}

type JoinOutput struct {
	Room      *tutti.Room
	Spectator bool
	// True si quedó en `pending` esperando que el admin lo apruebe (modo approval).
	Pending   bool
}

func (s *Service) Join(ctx context.Context, in JoinInput) (*JoinOutput, error) {
	if in.Code == "" {
		return nil, apperr.Invalid("code required")
	}
	r, err := s.repo.GetRoomByCode(ctx, strings.ToUpper(in.Code))
	if err != nil {
		return nil, err
	}
	if r.Status == tutti.StatusCancelled || r.Status == tutti.StatusFinished {
		return nil, apperr.Precondition("room is no longer available")
	}
	// Si la sala está jugando, entra como spectator.
	inGame := r.Status == tutti.StatusPlaying || r.Status == tutti.StatusVoting || r.Status == tutti.StatusResults
	if inGame {
		if existing, _ := s.repo.GetMember(ctx, r.ID, in.UserID); existing != nil {
			if existing.Status == tutti.MemberApproved || existing.Status == tutti.MemberPlaying {
				return &JoinOutput{Room: r, Spectator: false}, nil
			}
		}
		if err := s.repo.AddMember(ctx, &tutti.Member{
			RoomID: r.ID, UserID: in.UserID, Status: tutti.MemberSpectator,
		}); err != nil {
			return nil, err
		}
		return &JoinOutput{Room: r, Spectator: true}, nil
	}
	// Sala en lobby: chequea cupo.
	count, err := s.repo.CountActiveMembers(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	if count >= r.MaxPlayers && r.OwnerID != in.UserID {
		return nil, apperr.Precondition("room is full")
	}

	// Privacy enforcement: si la sala es privada, exigir PIN o flagear pending.
	target := tutti.MemberApproved
	pending := false
	if r.Visibility == tutti.VisibilityPrivate && r.PrivateMode != nil && r.OwnerID != in.UserID {
		switch *r.PrivateMode {
		case tutti.PrivateModePin:
			if r.PinHash == nil {
				return nil, apperr.Internal("pin not configured")
			}
			ok, _ := s.hasher.Compare(in.Pin, *r.PinHash)
			if !ok {
				return nil, apperr.Unauthorized("invalid pin")
			}
		case tutti.PrivateModeApproval:
			target = tutti.MemberPending
			pending = true
		}
	}

	if err := s.repo.AddMember(ctx, &tutti.Member{
		RoomID: r.ID, UserID: in.UserID, Status: target,
	}); err != nil {
		return nil, err
	}
	return &JoinOutput{Room: r, Spectator: false, Pending: pending}, nil
}

// UpdateConfigInput — actualizable sólo en lobby por el owner.
type UpdateConfigInput struct {
	Name        *string
	MaxPlayers  *int
	TotalRounds *int
	LetterMode  *tutti.LetterMode
	Categories  []string // nil = no change; [] = clear (rejected)
	Visibility  *tutti.Visibility
	PrivateMode *tutti.PrivateMode
	Pin         *string // si != nil → re-hash y guardar
}

func (s *Service) UpdateConfig(ctx context.Context, actorID, roomID shared.ID, in UpdateConfigInput) (*tutti.Room, error) {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.OwnerID != actorID {
		return nil, apperr.Forbidden("only owner can edit")
	}
	if r.Status != tutti.StatusLobby {
		return nil, apperr.Precondition("can only edit in lobby")
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return nil, apperr.Invalid("name cannot be empty")
		}
		r.Name = v
	}
	if in.MaxPlayers != nil {
		if *in.MaxPlayers < 3 || *in.MaxPlayers > 25 {
			return nil, apperr.Invalid("max_players must be 3-25")
		}
		r.MaxPlayers = *in.MaxPlayers
	}
	if in.TotalRounds != nil {
		if *in.TotalRounds < 1 || *in.TotalRounds > 10 {
			return nil, apperr.Invalid("total_rounds must be 1-10")
		}
		r.TotalRounds = *in.TotalRounds
	}
	if in.LetterMode != nil {
		if *in.LetterMode != tutti.LetterModeRandom && *in.LetterMode != tutti.LetterModeManual {
			return nil, apperr.Invalid("invalid letter_mode")
		}
		r.LetterMode = *in.LetterMode
	}
	if in.Categories != nil {
		cats := normalizeCategories(in.Categories)
		if len(cats) < 1 {
			return nil, apperr.Invalid("at least 1 category required")
		}
		r.Categories = cats
	}
	if in.Visibility != nil {
		r.Visibility = *in.Visibility
	}
	if in.PrivateMode != nil {
		if *in.PrivateMode != tutti.PrivateModePin && *in.PrivateMode != tutti.PrivateModeApproval {
			return nil, apperr.Invalid("invalid private_mode")
		}
		pm := *in.PrivateMode
		r.PrivateMode = &pm
	}
	if in.Pin != nil {
		if len(*in.Pin) < 4 || len(*in.Pin) > 8 {
			return nil, apperr.Invalid("pin must be 4-8 chars")
		}
		h, err := s.hasher.Hash(*in.Pin)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeInternal, "hash pin", err)
		}
		r.PinHash = &h
	}
	// Si la sala vuelve a pública, limpiamos modo y pin para no dejar restos.
	if r.Visibility == tutti.VisibilityPublic {
		r.PrivateMode = nil
		r.PinHash = nil
	}
	if err := s.repo.UpdateRoomConfig(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

// ApproveMember — el admin acepta o rechaza un miembro en `pending`.
// Idempotente: si ya no está pending, no falla.
func (s *Service) ApproveMember(ctx context.Context, actorID, roomID, targetID shared.ID, approve bool) error {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if r.OwnerID != actorID {
		return apperr.Forbidden("only owner can approve")
	}
	target := tutti.MemberApproved
	if !approve {
		target = tutti.MemberRejected
	}
	return s.repo.UpdateMemberStatus(ctx, roomID, targetID, target)
}

// StartRound — admin inicia una ronda nueva. Toma la siguiente letra.
type StartRoundInput struct {
	ActorID shared.ID
	RoomID  shared.ID
	// Sólo se usa cuando letter_mode = manual. Ignorado si random.
	Letter string
}

type StartRoundOutput struct {
	Round *tutti.Round
	Room  *tutti.Room
}

func (s *Service) StartRound(ctx context.Context, in StartRoundInput) (*StartRoundOutput, error) {
	r, err := s.repo.GetRoom(ctx, in.RoomID)
	if err != nil {
		return nil, err
	}
	if r.OwnerID != in.ActorID {
		return nil, apperr.Forbidden("only owner can start round")
	}
	if r.Status != tutti.StatusLobby && r.Status != tutti.StatusResults {
		return nil, apperr.Precondition("can't start round from current status")
	}
	if r.CurrentRound >= r.TotalRounds {
		return nil, apperr.Precondition("all rounds already played")
	}
	// Min players check (sólo para la PRIMERA ronda; después dejamos seguir).
	if r.CurrentRound == 0 {
		count, _ := s.repo.CountActiveMembers(ctx, r.ID)
		if count < MinPlayers {
			return nil, apperr.Precondition(fmt.Sprintf("need at least %d players", MinPlayers))
		}
	}

	// Elegir letra
	letter := strings.ToUpper(strings.TrimSpace(in.Letter))
	switch r.LetterMode {
	case tutti.LetterModeRandom:
		idxs, err := random.Pick(1, len(validLetters))
		if err != nil || len(idxs) == 0 {
			return nil, apperr.Wrap(apperr.CodeInternal, "pick letter", err)
		}
		letter = string(validLetters[idxs[0]])
	case tutti.LetterModeManual:
		if len(letter) != 1 || !strings.ContainsRune(validLetters, rune(letter[0])) {
			return nil, apperr.Invalid("letter must be a single A-Z")
		}
	}

	round := &tutti.Round{
		ID:          shared.NewID(),
		RoomID:      r.ID,
		RoundNumber: r.CurrentRound + 1,
		Letter:      letter,
	}
	if err := s.repo.CreateRound(ctx, round); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateCurrentRound(ctx, r.ID, round.RoundNumber); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateRoomStatus(ctx, r.ID, tutti.StatusPlaying); err != nil {
		return nil, err
	}
	r.CurrentRound = round.RoundNumber
	r.Status = tutti.StatusPlaying
	return &StartRoundOutput{Round: round, Room: r}, nil
}

// SubmitAnswer — un jugador escribe/actualiza su respuesta para una categoría.
// Idempotente: el cliente puede llamar varias veces por keystroke (debounced).
func (s *Service) SubmitAnswer(ctx context.Context, userID, roomID, roundID shared.ID, category, text string) error {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if r.Status != tutti.StatusPlaying {
		return apperr.Precondition("not in playing phase")
	}
	rd, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return err
	}
	if rd.RoomID != roomID {
		return apperr.Invalid("round doesn't belong to this room")
	}
	if rd.StoppedAt != nil {
		return apperr.Precondition("round already stopped")
	}
	// Spectators no pueden responder.
	if m, _ := s.repo.GetMember(ctx, roomID, userID); m != nil {
		if m.Status == tutti.MemberSpectator {
			return apperr.Forbidden("spectators cannot answer")
		}
	}
	// Categoría debe estar entre las de la sala.
	valid := false
	for _, c := range r.Categories {
		if c == category {
			valid = true
			break
		}
	}
	if !valid {
		return apperr.Invalid("invalid category")
	}
	a := &tutti.Answer{
		ID:       shared.NewID(),
		RoundID:  roundID,
		UserID:   userID,
		Category: category,
		Text:     strings.TrimSpace(text),
	}
	return s.repo.UpsertAnswer(ctx, a)
}

// CallStop — cualquier jugador puede gritar STOP. Cambia la fase a voting.
func (s *Service) CallStop(ctx context.Context, userID, roomID, roundID shared.ID) error {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if r.Status != tutti.StatusPlaying {
		return apperr.Precondition("not in playing phase")
	}
	if m, _ := s.repo.GetMember(ctx, roomID, userID); m != nil {
		if m.Status == tutti.MemberSpectator {
			return apperr.Forbidden("spectators cannot stop")
		}
	}
	if err := s.repo.SetRoundStopped(ctx, roundID, userID); err != nil {
		return err
	}
	return s.repo.UpdateRoomStatus(ctx, roomID, tutti.StatusVoting)
}

// VoteAnswer — voto de aprobación/rechazo sobre una respuesta de otro jugador.
// Idempotente: re-llamadas actualizan el voto. Default es "approved=true".
func (s *Service) VoteAnswer(ctx context.Context, voterID, roomID, answerID shared.ID, approved bool) error {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if r.Status != tutti.StatusVoting {
		return apperr.Precondition("not in voting phase")
	}
	if m, _ := s.repo.GetMember(ctx, roomID, voterID); m != nil {
		if m.Status == tutti.MemberSpectator {
			return apperr.Forbidden("spectators cannot vote")
		}
	}
	return s.repo.UpsertVote(ctx, &tutti.Vote{
		AnswerID: answerID, VoterID: voterID, Approved: approved,
	})
}

// FinishRoundOutput — resumen post-scoring para broadcast.
type FinishRoundOutput struct {
	Room       *tutti.Room
	Round      *tutti.Round
	Answers    []*tutti.Answer
	Votes      []*tutti.Vote
	// Si ya no quedan más rondas, el caller debe pasar a status=finished.
	GameOver   bool
}

// FinishRound — el admin cierra la fase de votación y se calcula scoring.
//
// Reglas de puntos por respuesta:
//   · Texto vacío → 0
//   · Voto mayoritario REJECTED → 0
//   · Voto APROBADO + única (case-insensitive vs otros aprobados de la misma categoría) → 10
//   · Voto APROBADO + compartida → 5
//
// Spectators no cuentan ni como votantes ni como autores.
func (s *Service) FinishRound(ctx context.Context, actorID, roomID, roundID shared.ID) (*FinishRoundOutput, error) {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.OwnerID != actorID {
		return nil, apperr.Forbidden("only owner can close voting")
	}
	if r.Status != tutti.StatusVoting {
		return nil, apperr.Precondition("not in voting phase")
	}
	rd, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	answers, err := s.repo.ListRoundAnswers(ctx, roundID)
	if err != nil {
		return nil, err
	}
	votes, err := s.repo.ListRoundVotes(ctx, roundID)
	if err != nil {
		return nil, err
	}
	members, err := s.repo.ListMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}

	// Cuántos jugadores activos hay (= electorado para mayoría)
	activeCount := 0
	memberByID := map[shared.ID]*tutti.Member{}
	for _, m := range members {
		memberByID[m.UserID] = m
		if m.Status == tutti.MemberApproved || m.Status == tutti.MemberPlaying {
			activeCount++
		}
	}

	// Mayoría: estricta — más de la mitad de activos rechazaron
	rejectThreshold := activeCount/2 + 1

	// Index: votos por answer
	votesByAnswer := map[shared.ID]struct{ approve, reject int }{}
	for _, v := range votes {
		rec := votesByAnswer[v.AnswerID]
		if v.Approved {
			rec.approve++
		} else {
			rec.reject++
		}
		votesByAnswer[v.AnswerID] = rec
	}

	// Para detectar "compartida" entre aprobados, agrupamos por (categoría, texto-normalizado)
	approvedByKey := map[string][]*tutti.Answer{}
	type key struct{ cat, txt string }
	keyOf := func(a *tutti.Answer) key {
		return key{cat: a.Category, txt: strings.ToLower(strings.TrimSpace(a.Text))}
	}
	keyStr := func(k key) string { return k.cat + "\x00" + k.txt }

	for _, a := range answers {
		// Excluye autores no activos del scoring
		m := memberByID[a.UserID]
		if m == nil || (m.Status != tutti.MemberApproved && m.Status != tutti.MemberPlaying) {
			continue
		}
		if strings.TrimSpace(a.Text) == "" {
			continue
		}
		rec := votesByAnswer[a.ID]
		// Si la mayoría rechaza → la consideramos rechazada
		if rec.reject >= rejectThreshold {
			continue
		}
		k := keyStr(keyOf(a))
		approvedByKey[k] = append(approvedByKey[k], a)
	}

	// Score per answer
	pointsByUser := map[shared.ID]int{}
	for _, a := range answers {
		points := 0
		k := keyStr(keyOf(a))
		group := approvedByKey[k]
		// ¿Está esta respuesta dentro del grupo aprobado?
		inGroup := false
		for _, g := range group {
			if g.ID == a.ID {
				inGroup = true
				break
			}
		}
		if inGroup {
			if len(group) == 1 {
				points = 10
			} else {
				points = 5
			}
		}
		a.Points = points
		_ = s.repo.SetAnswerPoints(ctx, a.ID, points)
		pointsByUser[a.UserID] += points
	}

	// Suma a member.score (acumulado de partida)
	for userID, p := range pointsByUser {
		if p == 0 {
			continue
		}
		_ = s.repo.AddPointsToMember(ctx, roomID, userID, p)
	}

	// Marcar ronda como finished
	_ = s.repo.SetRoundFinished(ctx, roundID)

	// Decidir transición
	gameOver := r.CurrentRound >= r.TotalRounds
	if gameOver {
		_ = s.repo.UpdateRoomStatus(ctx, roomID, tutti.StatusFinished)
		r.Status = tutti.StatusFinished
	} else {
		_ = s.repo.UpdateRoomStatus(ctx, roomID, tutti.StatusResults)
		r.Status = tutti.StatusResults
	}

	return &FinishRoundOutput{
		Room:     r,
		Round:    rd,
		Answers:  answers,
		Votes:    votes,
		GameOver: gameOver,
	}, nil
}

// ResetGame — admin puede reiniciar la partida (vuelve a lobby con scores en 0).
// Útil para "Jugar otra vez" tras el podio final.
func (s *Service) ResetGame(ctx context.Context, actorID, roomID shared.ID) error {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if r.OwnerID != actorID {
		return apperr.Forbidden("only owner can reset")
	}
	if err := s.repo.ResetMemberScores(ctx, roomID); err != nil {
		return err
	}
	if err := s.repo.UpdateCurrentRound(ctx, roomID, 0); err != nil {
		return err
	}
	return s.repo.UpdateRoomStatus(ctx, roomID, tutti.StatusLobby)
}

// Get — sala + miembros para mostrar la UI.
func (s *Service) Get(ctx context.Context, id shared.ID) (*tutti.Room, []*tutti.Member, error) {
	r, err := s.repo.GetRoom(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	ms, err := s.repo.ListMembers(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return r, ms, nil
}

// ListPublic — para el catálogo del juego.
func (s *Service) ListPublic(ctx context.Context, limit, offset int) ([]*tutti.Room, error) {
	return s.repo.ListPublicRooms(ctx, limit, offset)
}

// ListRoundAnswers — para que la UI muestre las respuestas en voting/results.
func (s *Service) ListRoundAnswers(ctx context.Context, roundID shared.ID) ([]*tutti.Answer, error) {
	return s.repo.ListRoundAnswers(ctx, roundID)
}

// CurrentRound — atajo para reload del cliente.
func (s *Service) CurrentRound(ctx context.Context, roomID shared.ID) (*tutti.Round, error) {
	return s.repo.GetCurrentRound(ctx, roomID)
}

// Leave — el usuario abandona la sala (status='left').
func (s *Service) Leave(ctx context.Context, userID, roomID shared.ID) error {
	return s.repo.UpdateMemberStatus(ctx, roomID, userID, tutti.MemberLeft)
}

// ===== Presence lifecycle =====
//
// Espejo de la API que tiene `application/room` (Impostor) para que main.go
// pueda manejar ambos juegos con el mismo patrón:
//   - HandleUserLeft  → cuando el usuario pierde la última conexión WS
//   - HandleUserJoined → cuando obtiene la primera conexión WS
//
// La idea es que cualquier juego nuevo implemente estos dos métodos con la
// misma firma y main.go los enrute por roomID sin saber qué juego es.

type PresenceAction int

const (
	PresenceActionNone PresenceAction = iota
	PresenceActionAdminTransferred
	PresenceActionRoomCancelled
	PresenceActionMemberRejoined
)

type PresenceResult struct {
	Action          PresenceAction
	NewOwnerID      shared.ID
	NewOwnerName    string
	NewOwnerChar    string
	NewOwnerBg      string
	NewOwnerColor   string
}

// HandleUserLeft — se llama cuando un user pierde su última conexión WS.
//
// Reglas:
//   - Sala cancelled/finished → no-op.
//   - En lobby/results: si era jugador activo, lo marcamos `left`. Si era
//     spectator también.
//   - En playing/voting: NO lo marcamos (puede reconectar dentro del grace).
//   - Si era el admin y quedan otros activos → transfer al más antiguo.
//   - Si no quedan miembros activos → la sala se cancela.
func (s *Service) HandleUserLeft(ctx context.Context, roomID, userID shared.ID) (*PresenceResult, error) {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.Status == tutti.StatusCancelled || r.Status == tutti.StatusFinished {
		return &PresenceResult{Action: PresenceActionNone}, nil
	}

	if mem, err := s.repo.GetMember(ctx, roomID, userID); err == nil && mem != nil {
		inLobbyPhase := r.Status == tutti.StatusLobby || r.Status == tutti.StatusResults
		isSpectator := mem.Status == tutti.MemberSpectator
		alreadyTerminal := mem.Status == tutti.MemberLeft || mem.Status == tutti.MemberKicked
		if !alreadyTerminal && (inLobbyPhase || isSpectator) {
			_ = s.repo.UpdateMemberStatus(ctx, roomID, userID, tutti.MemberLeft)
		}
	}

	members, err := s.repo.ListMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}
	active := []*tutti.Member{}
	for _, m := range members {
		if m.UserID == userID { continue }
		if m.Status == tutti.MemberApproved || m.Status == tutti.MemberPlaying {
			active = append(active, m)
		}
	}

	if len(active) == 0 {
		_ = s.repo.UpdateRoomStatus(ctx, roomID, tutti.StatusCancelled)
		return &PresenceResult{Action: PresenceActionRoomCancelled}, nil
	}

	if r.OwnerID != userID {
		return &PresenceResult{Action: PresenceActionNone}, nil
	}

	next := active[0]
	if err := s.repo.TransferOwnership(ctx, roomID, next.UserID); err != nil {
		return nil, err
	}
	return &PresenceResult{
		Action:        PresenceActionAdminTransferred,
		NewOwnerID:    next.UserID,
		NewOwnerName:  next.UserName,
		NewOwnerChar:  next.UserAvatarChar,
		NewOwnerBg:    next.UserAvatarBg,
		NewOwnerColor: next.UserAvatarColor,
	}, nil
}

// HandleUserJoined — primera conexión WS del usuario a la sala.
//
//   - Sala cancelled/finished → no-op.
//   - Miembro `left` + sala en lobby con cupo → restaurar a `approved`. Si
//     es el dueño original, además re-promociona a admin.
//   - Miembro `left` + sala en partida → restaurar como `spectator`.
//   - Dueño original con otro admin actual → re-promueve.
//   - Spectator reconecta → notifica al hub (los demás le quitan el "offline").
func (s *Service) HandleUserJoined(ctx context.Context, roomID, userID shared.ID) (*PresenceResult, error) {
	r, err := s.repo.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.Status == tutti.StatusCancelled || r.Status == tutti.StatusFinished {
		return &PresenceResult{Action: PresenceActionNone}, nil
	}

	m, err := s.repo.GetMember(ctx, roomID, userID)
	if err != nil || m == nil {
		return &PresenceResult{Action: PresenceActionNone}, nil
	}
	if m.Status == tutti.MemberKicked {
		return &PresenceResult{Action: PresenceActionNone}, nil
	}

	hydrate := func(action PresenceAction) *PresenceResult {
		u, _ := s.users.GetByID(ctx, userID)
		res := &PresenceResult{Action: action, NewOwnerID: userID}
		if u != nil {
			res.NewOwnerName  = u.Name
			res.NewOwnerChar  = u.AvatarChar
			res.NewOwnerBg    = u.AvatarBg
			res.NewOwnerColor = u.AvatarColor
		}
		return res
	}

	if m.Status == tutti.MemberLeft {
		inLobby := r.Status == tutti.StatusLobby || r.Status == tutti.StatusResults
		inGame  := r.Status == tutti.StatusPlaying || r.Status == tutti.StatusVoting

		var target tutti.MemberStatus
		switch {
		case inLobby:
			count, _ := s.repo.CountActiveMembers(ctx, roomID)
			if count >= r.MaxPlayers && r.OriginalOwnerID != userID {
				return &PresenceResult{Action: PresenceActionNone}, nil
			}
			target = tutti.MemberApproved
		case inGame:
			target = tutti.MemberSpectator
		default:
			return &PresenceResult{Action: PresenceActionNone}, nil
		}
		if err := s.repo.UpdateMemberStatus(ctx, roomID, userID, target); err != nil {
			return nil, err
		}
		res := hydrate(PresenceActionMemberRejoined)
		if r.OriginalOwnerID == userID && r.OwnerID != userID && inLobby {
			_ = s.repo.TransferOwnership(ctx, roomID, userID)
			res.Action = PresenceActionAdminTransferred
		}
		return res, nil
	}

	if r.OriginalOwnerID == userID && r.OwnerID != userID {
		if err := s.repo.TransferOwnership(ctx, roomID, userID); err != nil {
			return nil, err
		}
		return hydrate(PresenceActionAdminTransferred), nil
	}
	if m.Status == tutti.MemberSpectator {
		return hydrate(PresenceActionMemberRejoined), nil
	}
	return &PresenceResult{Action: PresenceActionNone}, nil
}

// RoomExists — atajo para el dispatcher de presence en main.go.
func (s *Service) RoomExists(ctx context.Context, roomID shared.ID) bool {
	_, err := s.repo.GetRoom(ctx, roomID)
	return err == nil
}

// LookupRoomByCode — sólo BUSCA la sala, sin agregar miembro. Lo usa el
// dispatcher /api/v1/games/join para decidir a qué juego pertenece un code
// ANTES de hacer un join. Devuelve not_found si no existe.
func (s *Service) LookupRoomByCode(ctx context.Context, code string) (*tutti.Room, error) {
	return s.repo.GetRoomByCode(ctx, strings.ToUpper(code))
}

func normalizeCategories(cs []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		// Limita longitud — defensivo contra abuso.
		if len(c) > 50 {
			c = c[:50]
		}
		key := strings.ToLower(c)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

// UsersRepo accessor para que main.go pueda hidratar payloads WS.
func (s *Service) UsersRepo() user.Repository { return s.users }
