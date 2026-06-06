package room

import (
	"context"
	"fmt"
	"strings"
	"time"

	"juegoimpostor.local/backend/internal/config"
	"juegoimpostor.local/backend/internal/domain/category"
	"juegoimpostor.local/backend/internal/domain/room"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/user"
	"juegoimpostor.local/backend/internal/infrastructure/currency"
	"juegoimpostor.local/backend/internal/infrastructure/security"
	apperr "juegoimpostor.local/backend/internal/platform/errors"
	"juegoimpostor.local/backend/internal/platform/random"
)

// Service maneja creación, configuración y acceso a salas.
//
// Las URLs públicas (links de invitación, redirects) se devuelven como PATHS
// relativos (ej: "/join?token=ABC"). El frontend prepende el origin actual
// usando window.location.origin — así la app puede vivir en cualquier dominio
// sin recompilar ni cambiar variables de entorno.
type Service struct {
	rooms      room.Repository
	users      user.Repository
	categories category.Repository
	rules      config.GameConfig
	hasher     security.Hasher
	fx         currency.Converter
}

func New(
	rooms room.Repository,
	users user.Repository,
	categories category.Repository,
	rules config.GameConfig,
	hasher security.Hasher,
	fx currency.Converter,
) *Service {
	return &Service{
		rooms:      rooms,
		users:      users,
		categories: categories,
		rules:      rules,
		hasher:     hasher,
		fx:         fx,
	}
}

type CreateInput struct {
	OwnerID          shared.ID
	Name             string
	MaxPlayers       int
	ImpostorsCount   int
	DiscussionRounds int

	HintShowCategory    bool
	HintShowFirstLetter bool
	HintShowLetterCount bool
	HintShowWordHints   bool

	Visibility  room.Visibility
	PrivateMode *room.PrivateMode
	Pin         *string

	IsBetting   bool
	BetAmount   float64 // en moneda del owner
	BetCurrency string  // se valida contra la del owner

	CategoryIDs []shared.ID
}

type CreateOutput struct {
	Room       *room.Room
	InviteLink string
	JoinURL    string
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*CreateOutput, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperr.Invalid("room name required")
	}
	if in.MaxPlayers < s.rules.MinPlayers || in.MaxPlayers > s.rules.MaxPlayers {
		return nil, apperr.Invalid(
			fmt.Sprintf("max_players must be between %d and %d",
				s.rules.MinPlayers, s.rules.MaxPlayers))
	}
	if in.ImpostorsCount < s.rules.MinImpostors || in.ImpostorsCount > s.rules.MaxImpostors {
		return nil, apperr.Invalid(
			fmt.Sprintf("impostors_count must be between %d and %d",
				s.rules.MinImpostors, s.rules.MaxImpostors))
	}
	if in.ImpostorsCount == 2 && in.MaxPlayers < s.rules.MinPlayersForTwoImpost {
		return nil, apperr.Invalid(
			fmt.Sprintf("two impostors require at least %d players",
				s.rules.MinPlayersForTwoImpost))
	}
	if in.DiscussionRounds == 0 { in.DiscussionRounds = 2 }
	if in.DiscussionRounds < 1 || in.DiscussionRounds > 5 {
		return nil, apperr.Invalid("discussion_rounds must be between 1 and 5")
	}
	if len(in.CategoryIDs) == 0 {
		return nil, apperr.Invalid("at least one category required")
	}

	// Validar visibilidad / modo privado
	if in.Visibility == "" {
		in.Visibility = room.VisibilityPublic
	}
	var pinHash *string
	if in.Visibility == room.VisibilityPrivate {
		mode := room.PrivateModeApproval
		if in.PrivateMode != nil {
			mode = *in.PrivateMode
		}
		in.PrivateMode = &mode
		if mode == room.PrivateModePin {
			pin := strings.TrimSpace(deref(in.Pin))
			if len(pin) < 4 || len(pin) > 8 {
				return nil, apperr.Invalid("pin must be 4-8 characters")
			}
			h, err := s.hasher.Hash(pin)
			if err != nil {
				return nil, apperr.Wrap(apperr.CodeInternal, "hash pin", err)
			}
			pinHash = &h
		}
	} else {
		in.PrivateMode = nil
	}

	// Validar apuesta
	owner, err := s.users.GetByID(ctx, in.OwnerID)
	if err != nil {
		return nil, err
	}
	if in.IsBetting {
		if in.BetCurrency == "" {
			in.BetCurrency = owner.CurrencyCode
		}
		usdAmount, err := s.fx.Convert(ctx, in.BetAmount, in.BetCurrency, "USD")
		if err != nil {
			return nil, apperr.Invalid("unsupported bet currency")
		}
		if usdAmount < s.rules.BetMinUSD || usdAmount > s.rules.BetMaxUSD {
			return nil, apperr.Invalid(
				fmt.Sprintf("bet must be between %.0f and %.0f USD equivalent",
					s.rules.BetMinUSD, s.rules.BetMaxUSD))
		}
	} else {
		in.BetAmount = 0
		in.BetCurrency = owner.CurrencyCode
	}

	code, err := random.RoomCode(6)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "code", err)
	}
	token, err := random.URLToken(24)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "token", err)
	}

	r := &room.Room{
		ID:               shared.NewID(),
		Code:             code,
		OwnerID:          in.OwnerID,
		OriginalOwnerID:  in.OwnerID, // creador queda registrado para futura re-promoción
		Name:             strings.TrimSpace(in.Name),
		Status:           room.StatusLobby,
		MaxPlayers:       in.MaxPlayers,
		ImpostorsCount:   in.ImpostorsCount,
		DiscussionRounds: in.DiscussionRounds,
		Hint: room.HintConfig{
			ShowCategory:    in.HintShowCategory,
			ShowFirstLetter: in.HintShowFirstLetter,
			ShowLetterCount: in.HintShowLetterCount,
			ShowWordHints:   in.HintShowWordHints,
		},
		Visibility:      in.Visibility,
		PrivateMode:     in.PrivateMode,
		PinHash:         pinHash,
		InviteLinkToken: token,
		IsBetting:       in.IsBetting,
		BetAmount:       in.BetAmount,
		BetCurrency:     strings.ToUpper(in.BetCurrency),
		CategoryIDs:     in.CategoryIDs,
	}
	if err := s.rooms.Create(ctx, r); err != nil {
		return nil, err
	}

	// Auto-aprobamos al dueño como miembro 'approved'
	if err := s.rooms.AddMember(ctx, &room.Member{
		ID:       shared.NewID(),
		RoomID:   r.ID,
		UserID:   in.OwnerID,
		Status:   room.MemberApproved,
		JoinedAt: time.Now(),
	}); err != nil {
		return nil, err
	}

	return &CreateOutput{
		Room:       r,
		InviteLink: s.inviteLink(r),
		JoinURL:    s.joinURL(r),
	}, nil
}

type JoinInput struct {
	UserID  shared.ID
	Code    string // o token
	Token   string
	Pin     string
}

type JoinOutput struct {
	Room      *room.Room
	Member    *room.Member
	Pending   bool // true si quedó como pending esperando aprobación
	Spectator bool // true si entró como espectador (partida en curso)
}

// Join intenta unirse a una sala.
//   - Si la sala está en lobby → joiner se vuelve approved (o pending/pin)
//   - Si la sala está en juego (in_progress/voting) → joiner entra como spectator
//   - Si la sala está cancelada/finished → rechaza
func (s *Service) Join(ctx context.Context, in JoinInput) (*JoinOutput, error) {
	var r *room.Room
	var err error
	switch {
	case in.Token != "":
		r, err = s.rooms.GetByInviteToken(ctx, in.Token)
	case in.Code != "":
		r, err = s.rooms.GetByCode(ctx, strings.ToUpper(in.Code))
	default:
		return nil, apperr.Invalid("code or token required")
	}
	if err != nil {
		return nil, err
	}
	if r.Status == room.StatusCancelled || r.Status == room.StatusFinished {
		return nil, apperr.Precondition("room is no longer available")
	}

	// Si la sala ya está jugando, el joiner entra como ESPECTADOR.
	// No valida cupo ni saldo: los espectadores no juegan.
	inGame := r.Status == room.StatusInProgress || r.Status == room.StatusVoting
	if inGame {
		// Verificamos si el usuario ya era miembro de la sala (estaba jugando
		// pero perdió conexión). En ese caso lo dejamos como aprobado/playing.
		if existing, _ := s.rooms.GetMember(ctx, r.ID, in.UserID); existing != nil {
			if existing.Status == room.MemberApproved || existing.Status == room.MemberPlaying {
				return &JoinOutput{Room: r, Member: existing, Pending: false, Spectator: false}, nil
			}
		}
		m := &room.Member{
			ID:       shared.NewID(),
			RoomID:   r.ID,
			UserID:   in.UserID,
			Status:   room.MemberSpectator,
			JoinedAt: time.Now(),
		}
		if err := s.rooms.AddMember(ctx, m); err != nil {
			return nil, err
		}
		return &JoinOutput{Room: r, Member: m, Pending: false, Spectator: true}, nil
	}

	// Sala en lobby: flujo normal
	count, err := s.rooms.CountActiveMembers(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	if count >= r.MaxPlayers {
		if r.OwnerID != in.UserID {
			return nil, apperr.Precondition("room is full")
		}
	}

	if r.IsBetting {
		u, err := s.users.GetByID(ctx, in.UserID)
		if err != nil {
			return nil, err
		}
		need, err := s.fx.Convert(ctx, r.BetAmount, r.BetCurrency, u.CurrencyCode)
		if err != nil {
			return nil, err
		}
		if u.Balance < need {
			return nil, apperr.Insufficient(
				fmt.Sprintf("insufficient balance: need %.2f %s", need, u.CurrencyCode))
		}
	}

	newStatus := room.MemberApproved
	if r.Visibility == room.VisibilityPrivate && r.PrivateMode != nil {
		switch *r.PrivateMode {
		case room.PrivateModePin:
			if r.PinHash == nil {
				return nil, apperr.Internal("pin not configured")
			}
			ok, _ := s.hasher.Compare(in.Pin, *r.PinHash)
			if !ok {
				return nil, apperr.Unauthorized("invalid pin")
			}
			newStatus = room.MemberApproved
		case room.PrivateModeApproval:
			if r.OwnerID == in.UserID {
				newStatus = room.MemberApproved
			} else {
				newStatus = room.MemberPending
			}
		}
	}

	m := &room.Member{
		ID:       shared.NewID(),
		RoomID:   r.ID,
		UserID:   in.UserID,
		Status:   newStatus,
		JoinedAt: time.Now(),
	}
	if newStatus == room.MemberApproved {
		now := time.Now()
		m.ApprovedAt = &now
	}
	if err := s.rooms.AddMember(ctx, m); err != nil {
		return nil, err
	}
	return &JoinOutput{Room: r, Member: m, Pending: newStatus == room.MemberPending}, nil
}

// ApproveMember debe ser invocado por el dueño de la sala.
func (s *Service) ApproveMember(ctx context.Context, actorID, roomID, memberUserID shared.ID, approve bool) error {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return err
	}
	if r.OwnerID != actorID {
		return apperr.Forbidden("only the owner can approve members")
	}
	target := room.MemberApproved
	if !approve {
		target = room.MemberRejected
	}
	return s.rooms.UpdateMemberStatus(ctx, roomID, memberUserID, target)
}

func (s *Service) Get(ctx context.Context, id shared.ID) (*room.Room, []*room.Member, error) {
	r, err := s.rooms.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	ms, err := s.rooms.ListMembers(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return r, ms, nil
}

func (s *Service) ListPublic(ctx context.Context, limit, offset int) ([]*room.Room, error) {
	return s.rooms.ListPublicLobbies(ctx, limit, offset)
}

// UserRepo permite a los handlers acceder al repo de usuarios cuando necesitan
// hidratar eventos (p. ej. WS broadcast con datos del miembro que se unió).
func (s *Service) UserRepo() user.Repository { return s.users }

// RoomExtras agrupa datos derivados que la home y otros lugares necesitan
// mostrar pero no viven en la fila de `rooms`:
//   - dueño actual (nombre y avatar) para "creado por X"
//   - conteo de miembros presentes (approved/playing/spectator) para "3/8"
//   - nombres de las categorías (no sólo IDs) — incluye "Todas" si la sala
//     usa todas las categorías activas del sistema
//
// Se calcula on-demand. Para una sala individual son 1-3 queries.
// Para ListPublic se hace batching/caching dentro del handler.
type RoomExtras struct {
	OwnerName        string
	OwnerAvatarChar  string
	OwnerAvatarBg    string
	OwnerAvatarColor string
	MembersCount     int
	CategoryNames    []string
}

// LoadExtras llena datos derivados de UNA sala. Si `members` ya se cargó
// (p. ej. en Get/Update), se reusa para evitar otra query.
func (s *Service) LoadExtras(ctx context.Context, r *room.Room, members []*room.Member) RoomExtras {
	ex := RoomExtras{}
	if u, err := s.users.GetByID(ctx, r.OwnerID); err == nil && u != nil {
		ex.OwnerName        = u.Name
		ex.OwnerAvatarChar  = u.AvatarChar
		ex.OwnerAvatarBg    = u.AvatarBg
		ex.OwnerAvatarColor = u.AvatarColor
	}
	if members != nil {
		for _, m := range members {
			if m.Status == room.MemberApproved || m.Status == room.MemberPlaying || m.Status == room.MemberSpectator {
				ex.MembersCount++
			}
		}
	} else {
		// Fallback a un COUNT cuando el caller no nos pasó members.
		if n, err := s.rooms.CountPresentMembers(ctx, r.ID); err == nil {
			ex.MembersCount = n
		}
	}
	ex.CategoryNames = s.resolveCategoryNames(ctx, r.CategoryIDs)
	return ex
}

// resolveCategoryNames traduce los UUIDs de categorías a nombres legibles.
// Si la sala apunta a TODAS las categorías activas, devuelve un único elemento
// "Todas" para que la UI lo muestre como un chip especial.
func (s *Service) resolveCategoryNames(ctx context.Context, ids []shared.ID) []string {
	if len(ids) == 0 {
		return nil
	}
	allCats, _ := s.categories.ListActive(ctx)
	if len(allCats) > 0 && len(ids) == len(allCats) {
		// Verifica que el conjunto sea idéntico (no sólo el size).
		set := map[shared.ID]struct{}{}
		for _, c := range allCats {
			set[c.ID] = struct{}{}
		}
		matches := true
		for _, id := range ids {
			if _, ok := set[id]; !ok {
				matches = false
				break
			}
		}
		if matches {
			return []string{"Todas"}
		}
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if c, err := s.categories.GetByID(ctx, id); err == nil && c != nil {
			names = append(names, c.Name)
		}
	}
	return names
}

// LoadExtrasBatch optimiza ListPublic: cargar varias salas implica resolver
// owner + count + categorías por cada una. Aquí cacheamos los users y la lista
// de categorías para no repetir queries.
func (s *Service) LoadExtrasBatch(ctx context.Context, rooms []*room.Room) []RoomExtras {
	out := make([]RoomExtras, len(rooms))
	userCache := map[shared.ID]*user.User{}
	allCats, _ := s.categories.ListActive(ctx)
	catByID := map[shared.ID]string{}
	for _, c := range allCats {
		catByID[c.ID] = c.Name
	}

	for i, r := range rooms {
		ex := RoomExtras{}
		u, ok := userCache[r.OwnerID]
		if !ok {
			u, _ = s.users.GetByID(ctx, r.OwnerID)
			userCache[r.OwnerID] = u
		}
		if u != nil {
			ex.OwnerName        = u.Name
			ex.OwnerAvatarChar  = u.AvatarChar
			ex.OwnerAvatarBg    = u.AvatarBg
			ex.OwnerAvatarColor = u.AvatarColor
		}
		if n, err := s.rooms.CountPresentMembers(ctx, r.ID); err == nil {
			ex.MembersCount = n
		}
		// Categorías
		if len(allCats) > 0 && len(r.CategoryIDs) == len(allCats) {
			set := map[shared.ID]struct{}{}
			for _, c := range allCats {
				set[c.ID] = struct{}{}
			}
			matches := true
			for _, id := range r.CategoryIDs {
				if _, ok := set[id]; !ok {
					matches = false
					break
				}
			}
			if matches {
				ex.CategoryNames = []string{"Todas"}
			}
		}
		if ex.CategoryNames == nil {
			ex.CategoryNames = make([]string, 0, len(r.CategoryIDs))
			for _, id := range r.CategoryIDs {
				if name, ok := catByID[id]; ok {
					ex.CategoryNames = append(ex.CategoryNames, name)
				}
			}
		}
		out[i] = ex
	}
	return out
}

// RoomByInviteToken se usa SÓLO para traducir links legacy `/join?token=...`
// (de antes de que el invite link fuera /r/{code}) al code actual y redirigir.
// No se usa en flujos nuevos.
func (s *Service) RoomByInviteToken(ctx context.Context, token string) (*room.Room, error) {
	return s.rooms.GetByInviteToken(ctx, token)
}

// LookupRoomByCode — sólo BUSCA la sala (sin side-effects). Lo usa el
// dispatcher /games/join para detectar a qué juego pertenece un code antes
// de ejecutar el Join real (que sí inserta member, broadcastea, etc).
func (s *Service) LookupRoomByCode(ctx context.Context, code string) (*room.Room, error) {
	return s.rooms.GetByCode(ctx, strings.ToUpper(code))
}

// UpdateConfigInput agrupa los campos editables. Sólo se aplican los que no son nil.
type UpdateConfigInput struct {
	Name                *string
	MaxPlayers          *int
	ImpostorsCount      *int
	DiscussionRounds    *int
	HintShowCategory    *bool
	HintShowFirstLetter *bool
	HintShowLetterCount *bool
	HintShowWordHints   *bool
	Visibility          *room.Visibility
	PrivateMode         *room.PrivateMode
	Pin                 *string
	IsBetting           *bool
	BetAmount           *float64
	BetCurrency         *string
	CategoryIDs         []shared.ID
}

// UpdateConfig — sólo el dueño en estado lobby puede editar la configuración.
func (s *Service) UpdateConfig(ctx context.Context, actorID, roomID shared.ID, in UpdateConfigInput) (*room.Room, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return nil, err }
	if r.OwnerID != actorID {
		return nil, apperr.Forbidden("only the owner can edit the room")
	}
	if r.Status != room.StatusLobby {
		return nil, apperr.Precondition("room config can only be edited in lobby")
	}

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if len(n) < 2 { return nil, apperr.Invalid("name too short") }
		r.Name = n
	}
	if in.MaxPlayers != nil {
		if *in.MaxPlayers < s.rules.MinPlayers || *in.MaxPlayers > s.rules.MaxPlayers {
			return nil, apperr.Invalid(fmt.Sprintf("max_players must be %d..%d",
				s.rules.MinPlayers, s.rules.MaxPlayers))
		}
		r.MaxPlayers = *in.MaxPlayers
	}
	if in.ImpostorsCount != nil {
		if *in.ImpostorsCount < s.rules.MinImpostors || *in.ImpostorsCount > s.rules.MaxImpostors {
			return nil, apperr.Invalid("impostors_count out of range")
		}
		r.ImpostorsCount = *in.ImpostorsCount
	}
	if r.ImpostorsCount == 2 && r.MaxPlayers < s.rules.MinPlayersForTwoImpost {
		return nil, apperr.Invalid(fmt.Sprintf("two impostors require at least %d max_players",
			s.rules.MinPlayersForTwoImpost))
	}
	if in.DiscussionRounds != nil {
		if *in.DiscussionRounds < 1 || *in.DiscussionRounds > 5 {
			return nil, apperr.Invalid("discussion_rounds must be 1..5")
		}
		r.DiscussionRounds = *in.DiscussionRounds
	}
	if in.HintShowCategory != nil   { r.Hint.ShowCategory   = *in.HintShowCategory }
	if in.HintShowFirstLetter != nil { r.Hint.ShowFirstLetter = *in.HintShowFirstLetter }
	if in.HintShowLetterCount != nil { r.Hint.ShowLetterCount = *in.HintShowLetterCount }
	if in.HintShowWordHints != nil   { r.Hint.ShowWordHints   = *in.HintShowWordHints }

	// Visibilidad / modo / pin
	if in.Visibility != nil {
		r.Visibility = *in.Visibility
		if r.Visibility == room.VisibilityPublic {
			r.PrivateMode = nil
			r.PinHash = nil
		} else if r.PrivateMode == nil {
			mode := room.PrivateModeApproval
			r.PrivateMode = &mode
		}
	}
	if r.Visibility == room.VisibilityPrivate && in.PrivateMode != nil {
		mode := *in.PrivateMode
		r.PrivateMode = &mode
		if mode == room.PrivateModePin {
			if in.Pin != nil && strings.TrimSpace(*in.Pin) != "" {
				pin := strings.TrimSpace(*in.Pin)
				if len(pin) < 4 || len(pin) > 8 {
					return nil, apperr.Invalid("pin must be 4-8 characters")
				}
				h, err := s.hasher.Hash(pin)
				if err != nil { return nil, apperr.Wrap(apperr.CodeInternal, "hash pin", err) }
				r.PinHash = &h
			} else if r.PinHash == nil {
				return nil, apperr.Invalid("pin required when private_mode=pin")
			}
		} else {
			r.PinHash = nil
		}
	} else if in.Pin != nil && r.Visibility == room.VisibilityPrivate && r.PrivateMode != nil && *r.PrivateMode == room.PrivateModePin {
		pin := strings.TrimSpace(*in.Pin)
		if len(pin) < 4 || len(pin) > 8 {
			return nil, apperr.Invalid("pin must be 4-8 characters")
		}
		h, err := s.hasher.Hash(pin)
		if err != nil { return nil, apperr.Wrap(apperr.CodeInternal, "hash pin", err) }
		r.PinHash = &h
	}

	// Apuestas
	if in.IsBetting != nil { r.IsBetting = *in.IsBetting }
	if !r.IsBetting {
		r.BetAmount = 0
	} else {
		if in.BetAmount != nil { r.BetAmount = *in.BetAmount }
		if in.BetCurrency != nil && *in.BetCurrency != "" {
			r.BetCurrency = strings.ToUpper(*in.BetCurrency)
		}
		if r.BetCurrency == "" {
			if u, err := s.users.GetByID(ctx, r.OwnerID); err == nil {
				r.BetCurrency = u.CurrencyCode
			}
		}
		usd, err := s.fx.Convert(ctx, r.BetAmount, r.BetCurrency, "USD")
		if err != nil {
			return nil, apperr.Invalid("unsupported bet currency")
		}
		if usd < s.rules.BetMinUSD || usd > s.rules.BetMaxUSD {
			return nil, apperr.Invalid(fmt.Sprintf(
				"bet must be between %.0f and %.0f USD equivalent",
				s.rules.BetMinUSD, s.rules.BetMaxUSD))
		}
	}

	// Categorías
	if in.CategoryIDs != nil {
		if len(in.CategoryIDs) == 0 {
			return nil, apperr.Invalid("at least one category required")
		}
		r.CategoryIDs = in.CategoryIDs
	}

	if err := s.rooms.UpdateConfig(ctx, r); err != nil {
		return nil, err
	}

	out, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return r, nil }
	return out, nil
}

// PresenceAction enumera qué acción tomó HandleUserLeft / HandleUserJoined.
type PresenceAction int

const (
	PresenceActionNone PresenceAction = iota
	// El admin se fue y el cargo se transfirió a otro miembro.
	PresenceActionAdminTransferred
	// La sala se canceló porque no quedan miembros activos.
	PresenceActionRoomCancelled
	// Un miembro que estaba `left` reabrió el WS (volvió el internet) y se
	// restauró su status a `approved`. main.go usa esto para broadcastear
	// player_joined a los demás.
	PresenceActionMemberRejoined
)

// HandleResult informa al hub qué acción se aplicó y a quién. Los campos
// NewOwner* viven aquí (en lugar de un sub-struct) para no romper el shape
// que el callback de main.go ya consume.
type HandleResult struct {
	Action          PresenceAction
	NewOwnerID      shared.ID   // AdminTransferred / MemberRejoined → id del afectado
	NewOwnerName    string
	NewOwnerChar    string
	NewOwnerBg      string
	NewOwnerColor   string
}

// HandleUserLeft se invoca cuando el Hub detecta que un usuario perdió su
// última conexión a la sala. Si era el admin, transfiere el cargo al miembro
// más antiguo aprobado. Si no quedan miembros activos, cancela la sala.
//
// Además, si la sala está en LOBBY (todavía no empezó la partida) o el usuario
// era un espectador, lo marca como `left` en la BD para que desaparezca de la
// lista de jugadores que ven los demás. Si está en PROGRESO/VOTING mantenemos
// su status para que pueda reconectar y continuar.
func (s *Service) HandleUserLeft(ctx context.Context, roomID, userID shared.ID) (*HandleResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.Status == room.StatusCancelled || r.Status == room.StatusFinished {
		return &HandleResult{Action: PresenceActionNone}, nil
	}

	// Cleanup del miembro desconectado.
	// - En lobby / starting: SIEMPRE marcar `left` — el usuario desapareció
	//   antes de empezar, no aporta nada quedarse en la lista.
	// - En partida (in_progress / voting): sólo si era espectador. Si era
	//   jugador, dejamos su status para soportar reconexión; la lógica del
	//   game ya manejó el impostor-desconectado en gameSvc.HandlePlayerLeft.
	if mem, err := s.rooms.GetMember(ctx, roomID, userID); err == nil && mem != nil {
		inLobbyPhase := r.Status == room.StatusLobby || r.Status == room.StatusStarting
		isSpectator := mem.Status == room.MemberSpectator
		alreadyTerminal := mem.Status == room.MemberLeft ||
			mem.Status == room.MemberKicked ||
			mem.Status == room.MemberRejected
		if !alreadyTerminal && (inLobbyPhase || isSpectator) {
			_ = s.rooms.UpdateMemberStatus(ctx, roomID, userID, room.MemberLeft)
		}
	}

	members, err := s.rooms.ListMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}
	// Candidatos a admin: aprobados o jugando, distintos al que se va.
	active := []*room.Member{}
	for _, m := range members {
		if m.UserID == userID { continue }
		if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
			active = append(active, m)
		}
	}

	if len(active) == 0 {
		// Sala vacía → cancelar
		_ = s.rooms.UpdateStatus(ctx, roomID, room.StatusCancelled)
		return &HandleResult{Action: PresenceActionRoomCancelled}, nil
	}

	if r.OwnerID != userID {
		return &HandleResult{Action: PresenceActionNone}, nil
	}

	// El admin se fue: el nuevo admin es el más antiguo (joinedAt asc).
	// El repo ya devuelve la lista ordenada por joined_at.
	next := active[0]
	if err := s.rooms.TransferOwnership(ctx, roomID, next.UserID); err != nil {
		return nil, err
	}
	return &HandleResult{
		Action:        PresenceActionAdminTransferred,
		NewOwnerID:    next.UserID,
		NewOwnerName:  next.UserName,
		NewOwnerChar:  next.UserAvatarChar,
		NewOwnerBg:    next.UserAvatarBg,
		NewOwnerColor: next.UserAvatarColor,
	}, nil
}

// HandleUserJoined se invoca cuando un usuario obtiene su PRIMERA conexión a
// la sala (via WS). Cubre dos casos:
//
//   1. RECONEXIÓN tras pérdida de red: si el miembro estaba `left` (porque
//      HandleUserLeft lo bajó al detectarse offline) y la sala sigue en lobby
//      con cupo, lo restauramos a `approved`. Para los demás clientes esto
//      dispara un `player_joined`, así su avatar reaparece en la lista.
//      Si el miembro era el dueño original, además se re-promueve.
//
//   2. RE-PROMOCIÓN del dueño original: el creador original vuelve a la sala
//      tras un admin transfer; recupera el cargo automáticamente.
//
// Estados terminales (kicked / rejected) NO se restauran: esas son decisiones
// permanentes del admin y deben respetarse aunque el usuario reabra el WS.
// MemberApproved sin más → no-op.
func (s *Service) HandleUserJoined(ctx context.Context, roomID, userID shared.ID) (*HandleResult, error) {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if r.Status == room.StatusCancelled || r.Status == room.StatusFinished {
		return &HandleResult{Action: PresenceActionNone}, nil
	}

	m, err := s.rooms.GetMember(ctx, roomID, userID)
	if err != nil || m == nil {
		// No es miembro de la sala — la membership real se crea vía /rooms/join.
		// Tener WS abierto sin membership no debe insertar nada.
		return &HandleResult{Action: PresenceActionNone}, nil
	}
	// Estados terminales: no se restaura ni se hace nada.
	if m.Status == room.MemberKicked || m.Status == room.MemberRejected {
		return &HandleResult{Action: PresenceActionNone}, nil
	}

	// --- Caso 1: Reconexión tras desconexión por red ---
	if m.Status == room.MemberLeft {
		// Sólo restauramos si la sala todavía permite incorporación:
		//   - lobby/starting → puede volver como approved
		//   - in_progress/voting → entra como spectator (la partida ya empezó)
		inLobbyPhase := r.Status == room.StatusLobby || r.Status == room.StatusStarting
		inGame       := r.Status == room.StatusInProgress || r.Status == room.StatusVoting

		var target room.MemberStatus
		if inLobbyPhase {
			// Verifica cupo. El dueño original siempre puede entrar.
			count, _ := s.rooms.CountActiveMembers(ctx, roomID)
			if count >= r.MaxPlayers && r.OriginalOwnerID != userID {
				return &HandleResult{Action: PresenceActionNone}, nil
			}
			target = room.MemberApproved
		} else if inGame {
			target = room.MemberSpectator
		} else {
			return &HandleResult{Action: PresenceActionNone}, nil
		}

		if err := s.rooms.UpdateMemberStatus(ctx, roomID, userID, target); err != nil {
			return nil, err
		}

		// Hidrata para que main.go pueda broadcastear player_joined con
		// nombre y avatar.
		u, _ := s.users.GetByID(ctx, userID)
		res := &HandleResult{Action: PresenceActionMemberRejoined, NewOwnerID: userID}
		if u != nil {
			res.NewOwnerName  = u.Name
			res.NewOwnerChar  = u.AvatarChar
			res.NewOwnerBg    = u.AvatarBg
			res.NewOwnerColor = u.AvatarColor
		}

		// Si además era el dueño original (y otro tomó el admin mientras estaba
		// offline), re-promociona en una segunda pasada usando la lógica de
		// abajo — pero como ya devolvemos el rejoin acá, main.go lo verá. La
		// re-promoción la dispara otra invocación al volver a entrar (al siguiente
		// reconnect), o la haremos inline acá:
		if r.OriginalOwnerID == userID && r.OwnerID != userID && inLobbyPhase {
			_ = s.rooms.TransferOwnership(ctx, roomID, userID)
			res.Action = PresenceActionAdminTransferred // tiene prioridad: indica los DOS cambios
		}

		return res, nil
	}

	// --- Caso 2: Dueño original vuelve y necesita re-promoción ---
	if r.OriginalOwnerID == userID && r.OwnerID != userID {
		if err := s.rooms.TransferOwnership(ctx, roomID, userID); err != nil {
			return nil, err
		}
		u, _ := s.users.GetByID(ctx, userID)
		res := &HandleResult{Action: PresenceActionAdminTransferred, NewOwnerID: userID}
		if u != nil {
			res.NewOwnerName  = u.Name
			res.NewOwnerChar  = u.AvatarChar
			res.NewOwnerBg    = u.AvatarBg
			res.NewOwnerColor = u.AvatarColor
		}
		return res, nil
	}

	// --- Caso 3: Spectator vuelve a conectarse (post-grace) ---
	// El user se desconectó durante la partida, expiró el grace y quedó
	// spectator. Ahora reabre el WS — necesitamos avisarle a los demás para
	// que su avatar deje de aparecer como "OFFLINE". Volvemos a usar el Action
	// MemberRejoined que ya dispara player_joined en main.go.
	if m.Status == room.MemberSpectator {
		u, _ := s.users.GetByID(ctx, userID)
		res := &HandleResult{Action: PresenceActionMemberRejoined, NewOwnerID: userID}
		if u != nil {
			res.NewOwnerName  = u.Name
			res.NewOwnerChar  = u.AvatarChar
			res.NewOwnerBg    = u.AvatarBg
			res.NewOwnerColor = u.AvatarColor
		}
		return res, nil
	}

	return &HandleResult{Action: PresenceActionNone}, nil
}

// KickMember expulsa a un miembro de la sala. Sólo el admin, sólo en lobby.
// El miembro queda con status = 'kicked' (no se elimina de la BD para auditoría).
func (s *Service) KickMember(ctx context.Context, actorID, roomID, targetID shared.ID) error {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return err }
	if r.OwnerID != actorID {
		return apperr.Forbidden("only the admin can kick members")
	}
	if r.Status != room.StatusLobby {
		return apperr.Precondition("can only kick in lobby")
	}
	if targetID == actorID {
		return apperr.Invalid("cannot kick yourself")
	}
	return s.rooms.UpdateMemberStatus(ctx, roomID, targetID, room.MemberKicked)
}

// Leave: el propio usuario abandona la sala explícitamente. Marca status='left'.
// El admin transfer y cancelación de sala vacía los maneja HandleUserLeft del
// presence callback cuando el WS efectivamente cierra.
func (s *Service) Leave(ctx context.Context, userID, roomID shared.ID) error {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return err }
	if r.Status == room.StatusCancelled {
		return nil
	}
	m, err := s.rooms.GetMember(ctx, roomID, userID)
	if err != nil { return err }
	if m.Status == room.MemberLeft || m.Status == room.MemberKicked || m.Status == room.MemberRejected {
		return nil
	}
	return s.rooms.UpdateMemberStatus(ctx, roomID, userID, room.MemberLeft)
}

// RoomsWithUser lista las salas donde el usuario está activo.
// El user handler lo usa para propagar updates de perfil.
func (s *Service) RoomsWithUser(ctx context.Context, userID shared.ID) ([]shared.ID, error) {
	return s.rooms.ListActiveRoomsForUser(ctx, userID)
}

// SetMemberSpectator convierte a un miembro en espectador (o lo devuelve a
// jugador) sin sacarlo de la sala. Sólo admin, sólo en lobby.
func (s *Service) SetMemberSpectator(ctx context.Context, actorID, roomID, targetID shared.ID, asSpectator bool) error {
	r, err := s.rooms.GetByID(ctx, roomID)
	if err != nil { return err }
	if r.OwnerID != actorID {
		return apperr.Forbidden("only the admin can change member roles")
	}
	if r.Status != room.StatusLobby {
		return apperr.Precondition("can only change roles in lobby")
	}
	if targetID == actorID {
		return apperr.Invalid("cannot change your own role")
	}
	newStatus := room.MemberApproved
	if asSpectator { newStatus = room.MemberSpectator }
	return s.rooms.UpdateMemberStatus(ctx, roomID, targetID, newStatus)
}

// HandleRoomEmpty se invoca cuando una sala se queda sin conexiones WS. No
// cancela la sala directamente (los miembros siguen en la BD); el ciclo de
// HandleUserLeft se encarga de eso si efectivamente nadie está activo.
func (s *Service) HandleRoomEmpty(ctx context.Context, roomID shared.ID) error {
	// Por ahora no hacemos nada extra — los HandleUserLeft individuales ya
	// transferieron admins y posiblemente cancelaron la sala. Dejamos este
	// hook para añadir limpieza periódica más adelante.
	_ = ctx; _ = roomID
	return nil
}

// inviteLink y joinURL devuelven PATHS relativos. El frontend completa la URL
// usando window.location.origin, así la app es portable entre dominios.
//
// Ambos apuntan a la misma ruta limpia /r/{code}. Go atiende ese path con el
// SPA fallback (sirve index.html); React Router la matchea con JoinPage, que
// llama a POST /rooms/join y ahí se aplican PIN / aprobación / "no disponible".
// El InviteLinkToken sigue en la BD por si más adelante se quiere un enlace
// secreto, pero ya no aparece en URLs públicas.
func (s *Service) inviteLink(r *room.Room) string {
	return "/r/" + r.Code
}

func (s *Service) joinURL(r *room.Room) string {
	return "/r/" + r.Code
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
