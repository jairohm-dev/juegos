package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"juegoimpostor.local/backend/internal/application/auth"
	categoryapp "juegoimpostor.local/backend/internal/application/category"
	gameapp "juegoimpostor.local/backend/internal/application/game"
	roomapp "juegoimpostor.local/backend/internal/application/room"
	tuttiapp "juegoimpostor.local/backend/internal/application/tutti"
	userapp "juegoimpostor.local/backend/internal/application/user"
	walletapp "juegoimpostor.local/backend/internal/application/wallet"
	"juegoimpostor.local/backend/internal/config"
	"juegoimpostor.local/backend/internal/domain/room"
	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/domain/tutti"
	"juegoimpostor.local/backend/internal/infrastructure/currency"
	httpapi "juegoimpostor.local/backend/internal/infrastructure/http"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
	"juegoimpostor.local/backend/internal/infrastructure/http/handlers"
	"juegoimpostor.local/backend/internal/infrastructure/postgres"
	"juegoimpostor.local/backend/internal/infrastructure/security"
	"juegoimpostor.local/backend/internal/infrastructure/ws"
	"juegoimpostor.local/backend/internal/platform/logger"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	log := logger.New(cfg.App.Env)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := postgres.NewPool(ctx, cfg.Postgres)
	if err != nil {
		log.Error("postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// repos
	users := postgres.NewUserRepo(pool)
	devices := postgres.NewDeviceRepo(pool)
	refreshTokens := postgres.NewRefreshTokenRepo(pool)
	categories := postgres.NewCategoryRepo(pool)
	words := postgres.NewWordRepo(pool)
	rooms := postgres.NewRoomRepo(pool)
	games := postgres.NewGameRepo(pool)
	wallets := postgres.NewWalletRepo(pool)
	tuttiRepo := postgres.NewTuttiRepo(pool)

	// security
	hasher := security.NewArgon2idHasher(
		cfg.Security.Argon2Time, cfg.Security.Argon2Memory,
		cfg.Security.Argon2Threads, cfg.Security.Argon2KeyLen,
		cfg.Security.PasswordPepper,
	)
	jwtMgr := security.NewJWTManager(
		cfg.Security.JWTAccessSecret, cfg.Security.JWTRefreshSecret,
		cfg.Security.JWTAccessTTL, cfg.Security.JWTRefreshTTL,
		cfg.App.Name,
	)
	limiter := security.NewIPLimiter(cfg.RateLimit.RPS, cfg.RateLimit.Burst)

	// infra
	fx := currency.NewStaticConverter()
	hub := ws.NewHub()
	ws.SetOriginChecker(cfg.CORS.AllowedOrigins)

	// services
	authSvc := auth.NewService(users, devices, refreshTokens, hasher, jwtMgr, cfg.Security.JWTRefreshTTL)
	userSvc := userapp.New(users, devices)
	categorySvc := categoryapp.New(categories)
	roomSvc := roomapp.New(rooms, users, categories, cfg.Game, hasher, fx)
	gameSvc := gameapp.New(rooms, users, words, games, wallets, fx, cfg.Game)
	walletSvc := walletapp.New(wallets)
	tuttiSvc := tuttiapp.New(tuttiRepo, users, hasher)

	// disconnectTracker arma timers en memoria para "perdonar" desconexiones
	// breves DURANTE partida (in_progress/voting). Si el jugador vuelve antes
	// del grace period, cancelamos el timer y nadie nota nada. Si no vuelve,
	// el timer dispara la lógica de salida real (impostor disconnect → fin de
	// ronda, etc).
	tracker := newDisconnectTracker()

	// playerInfo arma el payload estándar de presencia con datos del usuario.
	playerInfo := func(ctx context.Context, userID shared.ID) map[string]any {
		p := map[string]any{"user_id": userID.String()}
		if u, _ := roomSvc.UserRepo().GetByID(ctx, userID); u != nil {
			p["name"]         = u.Name
			p["avatar_char"]  = u.AvatarChar
			p["avatar_bg"]    = u.AvatarBg
			p["avatar_color"] = u.AvatarColor
		}
		return p
	}

	// applyDisconnect ejecuta TODA la lógica posterior a una desconexión real:
	// 1) broadcast player_left
	// 2) game service (round ends si era impostor, turn changed, etc)
	// 3) room service (admin transfer / cancel sala vacía)
	// 4) refresh del card en home si la sala sigue pública+activa
	//
	// Se llama directamente para lobby/spectator, o desde el timer del tracker
	// cuando un jugador en partida no vuelve a tiempo.
	// applyPostLeave ejecuta la lógica game + room + lobby tras una salida.
	// NO broadcastea player_left por sí solo — eso es responsabilidad del
	// caller (presence callback o RoomHandler.Leave) porque ese broadcast
	// debería incluir avatar/nombre que el caller ya tiene en mano.
	applyPostLeave := func(roomID, userID shared.ID) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		remaining := hub.UniqueUsersInRoom(roomID)

		if gres, err := gameSvc.HandlePlayerLeft(ctx, roomID, userID, remaining); err == nil && gres != nil {
			if gres.RoundFinished {
				hub.Broadcast(ws.Event{
					Type:   ws.EventRoundFinished,
					RoomID: roomID,
					Payload: map[string]any{
						"impostors_won":   gres.ImpostorsWon,
						"reason":          gres.Reason,
						"round_id":        gres.RoundID.String(),
						"revert_to_lobby": gres.RevertToLobby,
					},
				})
			}
			if gres.TurnAdvanced && gres.NextTurnUserID != nil {
				hub.Broadcast(ws.Event{
					Type:   ws.EventTurnChanged,
					RoomID: roomID,
					Payload: map[string]any{
						"round_id":         gres.RoundID.String(),
						"user_id":          gres.NextTurnUserID.String(),
						"discussion_round": gres.NextDiscussionRound,
						"reason":           "previous_player_disconnected",
					},
				})
			}
			if gres.VotingStarted {
				hub.Broadcast(ws.Event{
					Type:   ws.EventVotingStarted,
					RoomID: roomID,
					Payload: map[string]any{"round_id": gres.RoundID.String()},
				})
			}
		} else if err != nil {
			log.Error("presence game", "error", err, "room", roomID, "user", userID)
		}

		res, err := roomSvc.HandleUserLeft(ctx, roomID, userID)
		if err != nil {
			log.Error("presence room", "error", err, "room", roomID, "user", userID)
			return
		}
		switch res.Action {
		case roomapp.PresenceActionAdminTransferred:
			hub.Broadcast(ws.Event{
				Type:   ws.EventAdminChanged,
				RoomID: roomID,
				Payload: map[string]any{
					"user_id":      res.NewOwnerID.String(),
					"name":         res.NewOwnerName,
					"avatar_char":  res.NewOwnerChar,
					"avatar_bg":    res.NewOwnerBg,
					"avatar_color": res.NewOwnerColor,
				},
			})
		case roomapp.PresenceActionRoomCancelled:
			hub.Broadcast(ws.Event{
				Type:   ws.EventRoomCancelled,
				RoomID: roomID,
			})
			hub.Broadcast(ws.Event{
				Type:    ws.EventLobbyRoomRemoved,
				RoomID:  ws.LobbyRoomID,
				Payload: map[string]any{"id": roomID.String()},
			})
		}

		// Refresh del card en home si la sala sigue activa y pública.
		if rm, ms, err := roomSvc.Get(ctx, roomID); err == nil &&
			rm.Visibility == room.VisibilityPublic &&
			rm.Status != room.StatusCancelled && rm.Status != room.StatusFinished {
			roomResp := handlers.ToRoomResponse(rm, ms, "/r/"+rm.Code, "/r/"+rm.Code)
			handlers.ApplyRoomExtras(&roomResp, roomSvc.LoadExtras(ctx, rm, ms))
			hub.Broadcast(ws.Event{
				Type:    ws.EventLobbyRoomUpdated,
				RoomID:  ws.LobbyRoomID,
				Payload: roomResp,
			})
		}
	}

	// applyDisconnect — wrapper para flujos donde el caller NO ya broadcasteó
	// player_left (caso presencia/timer expirado). Hace el broadcast + post.
	applyDisconnect := func(roomID, userID shared.ID) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		hub.Broadcast(ws.Event{
			Type:    ws.EventPlayerLeft,
			RoomID:  roomID,
			Payload: playerInfo(ctx, userID),
		})
		cancel()
		applyPostLeave(roomID, userID)
	}

	// ===== Tutti Frutti: presence lifecycle =====
	//
	// Espejo de Impostor. La sintaxis es la misma — main.go acaba siendo el
	// "orquestador" que escucha el Hub y delega al juego correcto.

	// applyTuttiPostLeave — ejecuta HandleUserLeft + broadcasts + lobby update.
	applyTuttiPostLeave := func(roomID, userID shared.ID) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		res, err := tuttiSvc.HandleUserLeft(ctx, roomID, userID)
		if err != nil || res == nil {
			return
		}
		switch res.Action {
		case tuttiapp.PresenceActionAdminTransferred:
			hub.Broadcast(ws.Event{
				Type:   ws.EventTuttiAdminChanged,
				RoomID: roomID,
				Payload: map[string]any{
					"user_id":      res.NewOwnerID.String(),
					"name":         res.NewOwnerName,
					"avatar_char":  res.NewOwnerChar,
					"avatar_bg":    res.NewOwnerBg,
					"avatar_color": res.NewOwnerColor,
				},
			})
		case tuttiapp.PresenceActionRoomCancelled:
			hub.Broadcast(ws.Event{
				Type:   ws.EventTuttiRoomCancelled,
				RoomID: roomID,
			})
			hub.Broadcast(ws.Event{
				Type:    ws.EventLobbyTuttiRoomRemoved,
				RoomID:  ws.LobbyRoomID,
				Payload: map[string]any{"id": roomID.String()},
			})
		}
	}

	// applyTuttiDisconnect — broadcast tutti_player_left + post-leave.
	applyTuttiDisconnect := func(roomID, userID shared.ID) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		hub.Broadcast(ws.Event{
			Type:    ws.EventTuttiPlayerLeft,
			RoomID:  roomID,
			Payload: playerInfo(ctx, userID),
		})
		cancel()
		applyTuttiPostLeave(roomID, userID)
	}

	hub.SetPresence(func(ev ws.PresenceEvent, roomID, userID shared.ID) {
		bgctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		// ===== Dispatcher por juego =====
		// Detectamos a qué juego pertenece el roomID. Como tutti vs impostor
		// viven en tablas separadas, probamos ambos. (Las salas de games
		// virtuales como el lobby `LobbyRoomID` no existen físicamente y no
		// disparan presence — el `Hub.join/leave` salta el callback para esa.)
		isTutti := tuttiSvc.RoomExists(bgctx, roomID)

		switch ev {
		case ws.PresenceUserLeftRoom:
			if isTutti {
				rm, _, _ := tuttiSvc.Get(bgctx, roomID)
				inGame := rm != nil &&
					(rm.Status == tutti.StatusPlaying || rm.Status == tutti.StatusVoting)
				if inGame {
					hub.Broadcast(ws.Event{
						Type:    ws.EventTuttiPlayerDisconnected,
						RoomID:  roomID,
						Payload: playerInfo(bgctx, userID),
					})
					rID, uID := roomID, userID
					tracker.Schedule(rID, uID, disconnectGracePeriod, func() {
						applyTuttiDisconnect(rID, uID)
					})
					return
				}
				applyTuttiDisconnect(roomID, userID)
				return
			}

			// ===== Impostor (path por defecto) =====
			rm, _, _ := roomSvc.Get(bgctx, roomID)
			inGame := rm != nil &&
				(rm.Status == room.StatusInProgress || rm.Status == room.StatusVoting)

			if inGame {
				hub.Broadcast(ws.Event{
					Type:    ws.EventPlayerDisconnected,
					RoomID:  roomID,
					Payload: playerInfo(bgctx, userID),
				})
				rID, uID := roomID, userID
				tracker.Schedule(rID, uID, disconnectGracePeriod, func() {
					applyDisconnect(rID, uID)
				})
				return
			}
			applyDisconnect(roomID, userID)

		case ws.PresenceRoomEmpty:
			if isTutti {
				// Por ahora, sin acción especial; HandleUserLeft ya cancela cuando
				// no quedan miembros activos. Mantenemos el case por simetría.
				return
			}
			_ = roomSvc.HandleRoomEmpty(bgctx, roomID)

		case ws.PresenceUserJoinedRoom:
			if isTutti {
				// Si había timer pendiente (reconectó dentro del grace) → notifica
				// reconexión y termina; la partida nunca se enteró.
				if tracker.Cancel(roomID, userID) {
					hub.Broadcast(ws.Event{
						Type:    ws.EventTuttiPlayerReconnected,
						RoomID:  roomID,
						Payload: playerInfo(bgctx, userID),
					})
					return
				}
				res, err := tuttiSvc.HandleUserJoined(bgctx, roomID, userID)
				if err != nil || res == nil { return }
				switch res.Action {
				case tuttiapp.PresenceActionMemberRejoined,
					tuttiapp.PresenceActionAdminTransferred:
					hub.Broadcast(ws.Event{
						Type:   ws.EventTuttiPlayerJoined,
						RoomID: roomID,
						Payload: map[string]any{
							"user_id":      res.NewOwnerID.String(),
							"name":         res.NewOwnerName,
							"avatar_char":  res.NewOwnerChar,
							"avatar_bg":    res.NewOwnerBg,
							"avatar_color": res.NewOwnerColor,
							"reason":       "reconnected",
						},
					})
					if res.Action == tuttiapp.PresenceActionAdminTransferred {
						hub.Broadcast(ws.Event{
							Type:   ws.EventTuttiAdminChanged,
							RoomID: roomID,
							Payload: map[string]any{
								"user_id":      res.NewOwnerID.String(),
								"name":         res.NewOwnerName,
								"avatar_char":  res.NewOwnerChar,
								"avatar_bg":    res.NewOwnerBg,
								"avatar_color": res.NewOwnerColor,
								"reason":       "original_owner_returned",
							},
						})
					}
				}
				return
			}

			// ===== Impostor =====
			if tracker.Cancel(roomID, userID) {
				hub.Broadcast(ws.Event{
					Type:    ws.EventPlayerReconnected,
					RoomID:  roomID,
					Payload: playerInfo(bgctx, userID),
				})
				return
			}
			res, err := roomSvc.HandleUserJoined(bgctx, roomID, userID)
			if err != nil || res == nil {
				return
			}
			switch res.Action {
			case roomapp.PresenceActionMemberRejoined,
				roomapp.PresenceActionAdminTransferred:
				hub.Broadcast(ws.Event{
					Type:   ws.EventPlayerJoined,
					RoomID: roomID,
					Payload: map[string]any{
						"user_id":      res.NewOwnerID.String(),
						"name":         res.NewOwnerName,
						"avatar_char":  res.NewOwnerChar,
						"avatar_bg":    res.NewOwnerBg,
						"avatar_color": res.NewOwnerColor,
						"reason":       "reconnected",
					},
				})
				if res.Action == roomapp.PresenceActionAdminTransferred {
					hub.Broadcast(ws.Event{
						Type:   ws.EventAdminChanged,
						RoomID: roomID,
						Payload: map[string]any{
							"user_id":      res.NewOwnerID.String(),
							"name":         res.NewOwnerName,
							"avatar_char":  res.NewOwnerChar,
							"avatar_bg":    res.NewOwnerBg,
							"avatar_color": res.NewOwnerColor,
							"reason":       "original_owner_returned",
						},
					})
				}
			}
		}
	})

	// votingTimer dispara FinishRound automáticamente después de un período sin
	// nuevos votos. Lógica de dos fases:
	//   - settleDelay (3s): tras CADA voto reseteamos. Si no llegan más cambios
	//     en 3s, pasamos al countdown.
	//   - countdown (10s): broadcast voting_countdown_started; sigue corriendo
	//     a menos que llegue otro voto, que cancela y vuelve al settle.
	// Cuando el countdown expira → FinishRound automático.
	votingTimer := newVotingTimer()

	extPolls := newExtensionPollMgr()
	// Contador de extensiones usadas en la PARTIDA actual (en memoria, se
	// reinicia al arrancar otra ronda). Tracking por roomID.
	extUsedMu := sync.Mutex{}
	extUsed := map[shared.ID]int{}
	getExtUsed := func(roomID shared.ID) int {
		extUsedMu.Lock(); defer extUsedMu.Unlock()
		return extUsed[roomID]
	}
	incExtUsed := func(roomID shared.ID) {
		extUsedMu.Lock(); defer extUsedMu.Unlock()
		extUsed[roomID]++
	}
	resetExtUsed := func(roomID shared.ID) {
		extUsedMu.Lock(); defer extUsedMu.Unlock()
		delete(extUsed, roomID)
	}
	_ = resetExtUsed // se usa adentro de gameHandler.OnRoundStarted más abajo

	// activeVoters lista IDs de jugadores que tendrían voto en el extension
	// poll: aprobados o jugando, excluyendo espectadores.
	activeVoters := func(ctx context.Context, roomID shared.ID) []shared.ID {
		_, members, err := roomSvc.Get(ctx, roomID)
		if err != nil {
			return nil
		}
		out := []shared.ID{}
		for _, m := range members {
			if m.Status == room.MemberApproved || m.Status == room.MemberPlaying {
				out = append(out, m.UserID)
			}
		}
		return out
	}

	// resolveExtensionPoll cierra el poll y aplica la decisión:
	//   - shouldExtend == true: incrementa rondas, broadcast turn_changed para
	//     el primer turno de la nueva ronda extra.
	//   - shouldExtend == false: arranca votación (StartVoting + voting_started).
	// Se llama desde el callback de voto (cuando todos votaron o cuando hay
	// mayoría imposible de revertir) y desde el timer al expirar.
	var resolveExtensionPoll func(roomID, roundID shared.ID)
	resolveExtensionPoll = func(roomID, roundID shared.ID) {
		extendCount, voteNowCount, _, shouldExtend, ok := extPolls.Resolve(roomID)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if shouldExtend {
			incExtUsed(roomID)
			res, err := gameSvc.ExtendDiscussion(ctx, roomID, roundID)
			if err != nil {
				log.Error("extend discussion", "error", err)
				return
			}
			hub.Broadcast(ws.Event{
				Type:   ws.EventExtensionPollResolved,
				RoomID: roomID,
				Payload: map[string]any{
					"round_id":      roundID.String(),
					"extended":      true,
					"extend_votes":  extendCount,
					"vote_now_votes": voteNowCount,
					"new_total_rounds": res.NewTotalRounds,
				},
			})
			// Notifica el cambio de turno (primer jugador de la ronda extra)
			hub.Broadcast(ws.Event{
				Type:   ws.EventTurnChanged,
				RoomID: roomID,
				Payload: map[string]any{
					"round_id":         roundID.String(),
					"user_id":          res.NextUserID.String(),
					"discussion_round": res.NewDiscussionRound,
					"total_rounds":     res.NewTotalRounds,
					"reason":           "extension_granted",
				},
			})
			return
		}

		// Mayoría votó por ir a votación (o nadie votó / empate).
		hub.Broadcast(ws.Event{
			Type:   ws.EventExtensionPollResolved,
			RoomID: roomID,
			Payload: map[string]any{
				"round_id":     roundID.String(),
				"extended":     false,
				"extend_votes": extendCount,
				"vote_now_votes": voteNowCount,
			},
		})
		// Abrir la votación (sin check de owner — interno).
		if err := gameSvc.StartVotingInternal(ctx, roomID, roundID); err != nil {
			log.Error("start voting after extension", "error", err)
			return
		}
		hub.Broadcast(ws.Event{
			Type:   ws.EventVotingStarted,
			RoomID: roomID,
			Payload: map[string]any{"round_id": roundID.String()},
		})
	}

	// RoomHandler — el callback OnExplicitLeave cancela el grace timer (si
	// había) y aplica la lógica de salida inmediatamente. Sin esto, un user
	// que hace "Salir" durante la partida quedaría aún "esperando" en la lista
	// de los demás durante 15s sin sentido.
	// Tutti handler — paralelo a Room (Impostor). El callback OnExplicitLeave
	// aplica admin transfer + cancel sala vacía + lobby remove inmediatamente,
	// igual que su contraparte de Impostor.
	tuttiHandler := handlers.NewTuttiHandler(tuttiSvc, hub)
	tuttiHandler.OnExplicitLeave = func(roomID, userID shared.ID) {
		if cancelled := tracker.Cancel(roomID, userID); cancelled {
			hub.Broadcast(ws.Event{
				Type:    ws.EventTuttiPlayerReconnected,
				RoomID:  roomID,
				Payload: map[string]any{"user_id": userID.String(), "left_for_good": true},
			})
		}
		applyTuttiPostLeave(roomID, userID)
	}

	roomHandler := handlers.NewRoomHandler(roomSvc, hub)
	roomHandler.OnExplicitLeave = func(roomID, userID shared.ID) {
		if cancelled := tracker.Cancel(roomID, userID); cancelled {
			// Si había timer pendiente, también broadcastea que el user no
			// volverá: cancelamos el indicador "esperando" en otros clientes.
			hub.Broadcast(ws.Event{
				Type:   ws.EventPlayerReconnected, // limpia offlineIds en frontend
				RoomID: roomID,
				Payload: map[string]any{"user_id": userID.String(), "left_for_good": true},
			})
		}
		applyPostLeave(roomID, userID)
	}

	gameHandler := handlers.NewGameHandler(gameSvc, hub)
	gameHandler.OnVoteChanged = func(roomID, roundID shared.ID) {
		// Cualquier cambio cancela un countdown en curso (si lo había) y
		// reinicia el settle. El cliente esconde el reloj con esta señal.
		if cancelled := votingTimer.Cancel(roomID); cancelled {
			hub.Broadcast(ws.Event{
				Type:   ws.EventVotingCountdownCancelled,
				RoomID: roomID,
				Payload: map[string]any{"round_id": roundID.String()},
			})
		}
		// settle: si nadie cambia el voto en 3s, arrancamos countdown visible.
		votingTimer.Schedule(roomID, votingSettleDelay, func() {
			// Aviso al cliente que el reloj empieza ahora.
			hub.Broadcast(ws.Event{
				Type:   ws.EventVotingCountdownStarted,
				RoomID: roomID,
				Payload: map[string]any{
					"round_id":    roundID.String(),
					"duration_ms": int(votingCountdown / time.Millisecond),
				},
			})
			// Y schedule la finalización al final del countdown.
			votingTimer.Schedule(roomID, votingCountdown, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				out, err := gameSvc.FinishRoundByTimer(ctx, roomID, roundID)
				if err != nil {
					log.Error("voting auto-finish", "error", err, "room", roomID)
					return
				}
				payouts := map[string]float64{}
				for k, v := range out.Payouts {
					payouts[k.String()] = v
				}
				hub.Broadcast(ws.Event{
					Type:   ws.EventRoundFinished,
					RoomID: roomID,
					Payload: dto.FinishRoundResponse{
						ImpostorsWon: out.ImpostorsWon,
						TotalPotUSD:  out.TotalPot,
						HouseFeeUSD:  out.HouseFee,
						Payouts:      payouts,
					},
				})
			})
		})
	}

	// OnRoundStarted — limpia contadores de extensión que vivían por partida.
	gameHandler.OnRoundStarted = func(roomID, _ shared.ID) {
		resetExtUsed(roomID)
	}

	// OnDiscussionEnded — abre el extension poll cuando termina la última pista.
	// Si ya se usaron las extensiones máximas, fallback directo a votación.
	gameHandler.OnDiscussionEnded = func(roomID, roundID shared.ID) {
		used := getExtUsed(roomID)
		if used >= gameapp.MaxExtensions {
			// Sin más extensiones disponibles → votación directa.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := gameSvc.StartVotingInternal(ctx, roomID, roundID); err != nil {
				log.Error("start voting (max ext)", "error", err)
				return
			}
			hub.Broadcast(ws.Event{
				Type:   ws.EventVotingStarted,
				RoomID: roomID,
				Payload: map[string]any{"round_id": roundID.String()},
			})
			return
		}
		// Abrimos el poll. Si por algún motivo había uno activo, no hacemos nada.
		opened := extPolls.Open(roomID, roundID, used, func() {
			// Timer expiró → resolver con votos actuales.
			resolveExtensionPoll(roomID, roundID)
		})
		if !opened {
			return
		}
		hub.Broadcast(ws.Event{
			Type:   ws.EventExtensionPollStarted,
			RoomID: roomID,
			Payload: map[string]any{
				"round_id":         roundID.String(),
				"duration_ms":      int(extensionPollDuration / time.Millisecond),
				"extensions_used":  used,
				"max_extensions":   gameapp.MaxExtensions,
			},
		})
	}

	// OnExtensionVote — un jugador votó por extender o por ir a votación.
	gameHandler.OnExtensionVote = func(roomID, roundID, voterID shared.ID, extend bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		voters := activeVoters(ctx, roomID)
		extendCount, voteNowCount, allVoted, ok := extPolls.Vote(roomID, voterID, extend, voters)
		if !ok {
			return
		}
		// Broadcast del estado del poll para que la UI muestre los conteos.
		hub.Broadcast(ws.Event{
			Type:   ws.EventExtensionPollVote,
			RoomID: roomID,
			Payload: map[string]any{
				"round_id":       roundID.String(),
				"extend_votes":   extendCount,
				"vote_now_votes": voteNowCount,
				"total_voters":   len(voters),
			},
		})
		// Si todos votaron, resolver de inmediato sin esperar al timer.
		if allVoted {
			go resolveExtensionPoll(roomID, roundID)
		}
	}

	// handlers
	deps := httpapi.RouterDeps{
		Config:   cfg,
		JWT:      jwtMgr,
		Limiter:  limiter,
		Auth:     handlers.NewAuthHandler(authSvc),
		User:     handlers.NewUserHandler(userSvc, roomSvc, gameSvc, hub),
		Category: handlers.NewCategoryHandler(categorySvc),
		Room:     roomHandler,
		Game:     gameHandler,
		Wallet:   handlers.NewWalletHandler(walletSvc),
		Tutti:    tuttiHandler,
		Games:    handlers.NewGamesHandler(roomSvc, tuttiSvc, hub),
		WS:       handlers.NewWSHandler(hub, jwtMgr),
	}
	mux := httpapi.New(deps)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server listening", "addr", srv.Addr, "env", cfg.App.Env)
		if cfg.TLS.Enabled {
			errCh <- srv.ListenAndServeTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile)
		} else {
			errCh <- srv.ListenAndServe()
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("shutting down")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", "error", err)
		}
	}

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
}

// disconnectGracePeriod — cuánto esperamos antes de aplicar la lógica de
// salida cuando un jugador pierde la conexión DURANTE una partida en curso.
// Si vuelve antes, el timer se cancela y la partida sigue como si nada.
//
// Después de este período, el jugador queda como ESPECTADOR (sale de la
// ronda actual pero NO de la sala). Si vuelve a conectarse, verá la partida
// con su avatar opaco hasta que la ronda termine — en ese momento la lógica
// de promoción lo devuelve a miembro activo para la siguiente.
const disconnectGracePeriod = 15 * time.Second

// disconnectTracker mantiene timers en memoria por (roomID, userID). Permite
// "perdonar" desconexiones cortas — clave para móviles con red intermitente.
// No persiste a disco: si el servidor se reinicia, todos los grace periods
// activos se pierden (los jugadores tendrán que volver a unirse).
type disconnectTracker struct {
	mu      sync.Mutex
	pending map[string]*time.Timer
}

func newDisconnectTracker() *disconnectTracker {
	return &disconnectTracker{pending: map[string]*time.Timer{}}
}

func (t *disconnectTracker) key(roomID, userID shared.ID) string {
	return roomID.String() + "|" + userID.String()
}

// Schedule arma un timer que disparará fn si nadie llama a Cancel antes. Si
// ya había un timer con el mismo (room,user), lo reemplaza (reset).
func (t *disconnectTracker) Schedule(roomID, userID shared.ID, after time.Duration, fn func()) {
	k := t.key(roomID, userID)
	t.mu.Lock()
	defer t.mu.Unlock()
	if existing, ok := t.pending[k]; ok {
		existing.Stop()
	}
	t.pending[k] = time.AfterFunc(after, func() {
		t.mu.Lock()
		delete(t.pending, k)
		t.mu.Unlock()
		fn()
	})
}

// Cancel detiene el timer pendiente si existía. Devuelve true cuando había
// algo que cancelar (i.e. el usuario alcanzó a volver dentro del grace).
func (t *disconnectTracker) Cancel(roomID, userID shared.ID) bool {
	k := t.key(roomID, userID)
	t.mu.Lock()
	defer t.mu.Unlock()
	if timer, ok := t.pending[k]; ok {
		timer.Stop()
		delete(t.pending, k)
		return true
	}
	return false
}

// --- votingTimer ---
//
// Lógica de finalización automática de la votación. Dos fases consecutivas:
//
//   - settle (votingSettleDelay = 3s): tras CADA voto se reagenda. Si nadie
//     cambia nada en 3s, pasamos al countdown.
//   - countdown (votingCountdown = 10s): el cliente lo ve como cuenta regresiva.
//     Si llega otro voto, se cancela todo y volvemos al settle. Si expira,
//     se llama a FinishRoundByTimer y se broadcastea round_finished.
//
// Por sala sólo hay un timer activo a la vez. Si la sala se cancela mientras
// el timer corre, expira igual pero la lógica de FinishRoundByTimer se
// encuentra con StatusCancelled/Finished y no hace nada destructivo.
const (
	votingSettleDelay = 3 * time.Second
	votingCountdown   = 10 * time.Second
)

type votingTimer struct {
	mu      sync.Mutex
	pending map[shared.ID]*time.Timer
}

func newVotingTimer() *votingTimer {
	return &votingTimer{pending: map[shared.ID]*time.Timer{}}
}

func (t *votingTimer) Schedule(roomID shared.ID, after time.Duration, fn func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if existing, ok := t.pending[roomID]; ok {
		existing.Stop()
	}
	t.pending[roomID] = time.AfterFunc(after, func() {
		t.mu.Lock()
		delete(t.pending, roomID)
		t.mu.Unlock()
		fn()
	})
}

func (t *votingTimer) Cancel(roomID shared.ID) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if timer, ok := t.pending[roomID]; ok {
		timer.Stop()
		delete(t.pending, roomID)
		return true
	}
	return false
}

// --- extensionPollMgr ---
//
// Estado en memoria del "extension poll": pregunta corta tras la última ronda
// de discusión donde cada jugador vota "una ronda más" vs "ir a votar ya".
//
// Si la MAYORÍA de jugadores activos (excluyendo espectadores) pide otra ronda,
// se suma una ronda extra (hasta MaxExtensions). Si no, o si el timer expira
// sin mayoría definida, arranca la votación.
//
// Una sala puede tener UN poll activo a la vez. Si por algún motivo se intenta
// abrir otro mientras hay uno corriendo, se ignora.
const extensionPollDuration = 10 * time.Second

type extensionPollVote struct {
	Extend bool // true = "una ronda más", false = "ir a votar"
}

type extensionPollState struct {
	roomID         shared.ID
	roundID        shared.ID
	votes          map[shared.ID]extensionPollVote
	extensionsUsed int
	timer          *time.Timer
	resolved       bool
}

type extensionPollMgr struct {
	mu    sync.Mutex
	polls map[shared.ID]*extensionPollState // por roomID
}

func newExtensionPollMgr() *extensionPollMgr {
	return &extensionPollMgr{polls: map[shared.ID]*extensionPollState{}}
}

// Open arma un poll nuevo. Devuelve false si ya había uno activo (no duplica).
// El timer corre en background; cuando expira, llama a onExpire para que el
// caller resuelva. La función onExpire NO debe llamar a Resolve por sí misma
// para evitar deadlock — se hace afuera.
func (m *extensionPollMgr) Open(roomID, roundID shared.ID, extensionsUsed int, onExpire func()) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.polls[roomID]; exists {
		return false
	}
	state := &extensionPollState{
		roomID:         roomID,
		roundID:        roundID,
		votes:          map[shared.ID]extensionPollVote{},
		extensionsUsed: extensionsUsed,
	}
	state.timer = time.AfterFunc(extensionPollDuration, onExpire)
	m.polls[roomID] = state
	return true
}

// Vote registra el voto de un usuario en el poll activo. Devuelve el estado
// actualizado (votos totales por opción) y `done=true` si TODOS los votantes
// elegibles ya votaron (caller puede resolver de inmediato).
//
// activeUserIDs lista todos los usuarios que podrían votar (= miembros
// activos no-espectadores). El caller la calcula y nos la pasa.
func (m *extensionPollMgr) Vote(roomID, voterID shared.ID, extend bool, activeUserIDs []shared.ID) (extendCount, voteNowCount int, allVoted bool, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, exists := m.polls[roomID]
	if !exists || p.resolved {
		return 0, 0, false, false
	}
	p.votes[voterID] = extensionPollVote{Extend: extend}
	for _, v := range p.votes {
		if v.Extend { extendCount++ } else { voteNowCount++ }
	}
	allVoted = len(p.votes) >= len(activeUserIDs)
	return extendCount, voteNowCount, allVoted, true
}

// Resolve cierra el poll y devuelve los conteos finales. shouldExtend es true
// si la mayoría votó por extender (estricta — empate va a votación).
func (m *extensionPollMgr) Resolve(roomID shared.ID) (extendCount, voteNowCount, extensionsUsed int, shouldExtend bool, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, exists := m.polls[roomID]
	if !exists || p.resolved {
		return 0, 0, 0, false, false
	}
	if p.timer != nil {
		p.timer.Stop()
	}
	p.resolved = true
	for _, v := range p.votes {
		if v.Extend { extendCount++ } else { voteNowCount++ }
	}
	extensionsUsed = p.extensionsUsed
	shouldExtend = extendCount > voteNowCount
	delete(m.polls, roomID)
	return
}
