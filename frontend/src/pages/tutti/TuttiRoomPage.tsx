import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { tuttiApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { Avatar, Icon } from '@/components/Avatar';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { PlayerChip } from '@/components/PlayerChip';
import { InviteTile } from '@/components/InviteTile';
import { CopyInviteCard } from '@/components/CopyInviteCard';
import { TuttiLobbyConfigEditor } from '@/components/TuttiLobbyConfigEditor';
import { PendingApprovalView } from '@/components/PendingApprovalView';
import { PendingMembersCard } from '@/components/PendingMembersCard';
import { RoomSocket, type WSEvent } from '@/api/ws';
import { absoluteUrl } from '@/api/url';
import type { TuttiRoomResponse, TuttiAnswer } from '@/api/types';

// Accent color de la marca de este juego — define la corona del admin,
// el botón "+", los chips activos, etc. Centralizado para mantener
// consistencia entre los componentes.
const TUTTI_ACCENT = '#ffb020';

type Phase = TuttiRoomResponse['status'] | 'stop_banner';

/**
 * TuttiRoomPage — sala completa del juego Tutti Frutti.
 *
 * Maneja las 5 fases del juego:
 *   - lobby         → esperando jugadores + admin inicia
 *   - playing       → grid de inputs por categoría + botón STOP grande
 *   - stop_banner   → overlay "STOP" 1.5s antes de pasar a voting
 *   - voting        → grilla de respuestas con switches verde/rojo
 *   - results       → tabla con puntos de la ronda + botón siguiente
 *   - finished      → podio final con top 3 grandes + resto en lista
 *
 * Comunicación en tiempo real: el RoomSocket genérico recibe eventos
 * `tutti_*` y los multiplexa. La lista de answers se mantiene sincronizada
 * vía broadcasts del backend tras cada SubmitAnswer/Vote.
 */
export function TuttiRoomPage() {
  const { id } = useParams<{ id: string }>();
  const nav = useNavigate();
  const user = useAuthStore((s) => s.user);

  const [room, setRoom] = useState<TuttiRoomResponse | null>(null);
  const [currentRoundId, setCurrentRoundId] = useState<string | null>(null);
  const [answers, setAnswers] = useState<TuttiAnswer[]>([]);
  const [votes, setVotes] = useState<Record<string, Record<string, boolean>>>({}); // answer_id → voter_id → approved
  const [stopBanner, setStopBanner] = useState<{ name?: string } | null>(null);
  const [manualLetter, setManualLetter] = useState('');
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  // Mi respuesta por categoría (cliente-only — solo se manda al servidor)
  const [myAnswers, setMyAnswers] = useState<Record<string, string>>({});
  const wsRef = useRef<RoomSocket | null>(null);

  const me = useMemo(() => room?.members?.find((m) => m.user_id === user?.id), [room, user]);
  const isOwner = !!user && room?.owner_id === user.id;
  const isSpectator = me?.status === 'spectator';
  const isPending = me?.status === 'pending';
  const phase: Phase = stopBanner ? 'stop_banner' : (room?.status ?? 'lobby');

  // Pendientes de aprobación (admin los ve y los acepta/rechaza).
  const pendingMembers = useMemo(
    () => (room?.members ?? []).filter((m) => m.status === 'pending'),
    [room],
  );

  // Members ordenados por score desc (para podio)
  const sortedMembers = useMemo(() => {
    if (!room?.members) return [];
    return [...room.members]
      .filter((m) => m.status === 'approved' || m.status === 'playing' || m.status === 'spectator')
      .sort((a, b) => b.score - a.score);
  }, [room]);

  const reload = async () => {
    if (!id) return;
    try {
      const r = await tuttiApi.get(id);
      setRoom(r);
    } catch (e: any) {
      setErr(e?.message ?? 'Error');
    }
  };

  // WS
  useEffect(() => {
    if (!id) return;
    void reload();
    const ws = new RoomSocket(id);
    ws.connect();
    wsRef.current = ws;
    const off = ws.on(onEvent);
    return () => { off(); ws.close(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const onEvent = (evt: WSEvent) => {
    const p = evt.payload || {};
    switch (evt.type) {
      case 'tutti_room_updated':
        setRoom(p as TuttiRoomResponse);
        break;
      case 'tutti_player_joined':
      case 'tutti_player_left':
      case 'tutti_approval_pending':
        void reload();
        break;
      case 'tutti_approved':
        // Si yo fui el aprobado, recargo (cambio mi status a approved).
        void reload();
        break;
      case 'tutti_rejected':
        // Si yo fui rechazado, vuelvo al catálogo del juego.
        if (p.user_id === user?.id) {
          setErr('El admin rechazó tu solicitud para unirte.');
          window.setTimeout(() => nav('/games/tutti-frutti', { replace: true }), 1600);
        } else {
          void reload();
        }
        break;
      case 'tutti_admin_changed':
        if (p.name) {
          // Si soy el nuevo admin, no muestro toast — RoomPage me lo confirma con la UI.
          // No tengo `user` en el state aquí; mejor uso reload + dejarlo silencioso.
        }
        void reload();
        break;
      case 'tutti_room_cancelled':
        // El admin se fue solo y la sala se cerró. Volvemos al catálogo del juego.
        setErr('La sala se cerró: el último jugador salió.');
        window.setTimeout(() => nav('/games/tutti-frutti', { replace: true }), 1500);
        break;
      case 'tutti_player_disconnected':
      case 'tutti_player_reconnected':
        // Por ahora no movemos UI de offline en Tutti; el reload tras leave real
        // se encarga. Espacio reservado para futura mejora con offlineIds set.
        break;
      case 'tutti_round_started':
        setCurrentRoundId(p.round_id);
        setAnswers([]); setVotes({}); setMyAnswers({});
        setStopBanner(null);
        void reload();
        break;
      case 'tutti_answer_updated':
        // Sólo notifica progreso (qué usuario llenó qué categoría) — no exponer text.
        // No hacemos nada aquí más allá de un indicador visual futuro.
        break;
      case 'tutti_stop': {
        setStopBanner({ name: p.stopped_by_name });
        if (Array.isArray(p.answers)) setAnswers(p.answers as TuttiAnswer[]);
        // 1.8s del banner, luego pasamos a voting (que ya estará seteado por el server)
        window.setTimeout(() => {
          setStopBanner(null);
          void reload();
        }, 1800);
        break;
      }
      case 'tutti_vote_updated': {
        const ansId = p.answer_id as string;
        const voterId = p.voter_id as string;
        const approved = !!p.approved;
        setVotes((prev) => ({
          ...prev,
          [ansId]: { ...(prev[ansId] || {}), [voterId]: approved },
        }));
        break;
      }
      case 'tutti_round_finished':
      case 'tutti_game_finished':
        if (p.room) setRoom(p.room as TuttiRoomResponse);
        if (Array.isArray(p.answers)) setAnswers(p.answers as TuttiAnswer[]);
        // Resetea votos para próxima ronda
        if (evt.type === 'tutti_round_finished') {
          // mantiene answers para los results
        }
        break;
    }
  };

  const submitAnswer = (category: string, text: string) => {
    if (!id || !currentRoundId) return;
    void tuttiApi.answer(id, currentRoundId, category, text).catch(() => {});
  };
  const callStop = async () => {
    if (!id || !currentRoundId) return;
    try { await tuttiApi.stop(id, currentRoundId); } catch (e: any) { setErr(e?.message); }
  };
  const vote = async (answerId: string, approved: boolean) => {
    if (!id) return;
    // Optimista
    setVotes((prev) => ({
      ...prev,
      [answerId]: { ...(prev[answerId] || {}), [user?.id ?? '']: approved },
    }));
    try { await tuttiApi.vote(id, answerId, approved); }
    catch (e: any) { setErr(e?.message); }
  };
  const finishRound = async () => {
    if (!id || !currentRoundId) return;
    try { await tuttiApi.finish(id, currentRoundId); } catch (e: any) { setErr(e?.message); }
  };
  const startRound = async () => {
    if (!id) return;
    try {
      const letter = room?.letter_mode === 'manual' ? manualLetter.toUpperCase() : undefined;
      const out = await tuttiApi.start(id, letter);
      setCurrentRoundId(out.round_id);
      setManualLetter('');
    } catch (e: any) { setErr(e?.message ?? 'No se pudo iniciar'); }
  };
  const resetGame = async () => {
    if (!id) return;
    try { await tuttiApi.reset(id); } catch (e: any) { setErr(e?.message); }
  };
  const approveMember = async (userId: string, approve: boolean) => {
    if (!id) return;
    try { await tuttiApi.approve(id, userId, approve); }
    catch (e: any) { setErr(e?.message ?? 'No se pudo'); }
  };

  if (!room) {
    return <div className="screen pad" style={{ justifyContent: 'center', textAlign: 'center' }}>
      <p className="dim">Cargando…</p>
    </div>;
  }

  return (
    <div className="screen">
      <div className="topbar">
        <button className="icon-btn" onClick={() => setConfirmLeave(true)}>
          <Icon name="back" size={20} />
        </button>
        <div className="title" style={{ fontSize: '1em' }}>{room.name}</div>
        <span className="chip" style={{ letterSpacing: '.12em', fontWeight: 700 }}>{room.code}</span>
      </div>

      {isSpectator && (
        <div style={{
          padding: '8px 16px', background: 'color-mix(in oklab, #ffb020 14%, transparent)',
          borderBottom: '1px solid var(--border)', textAlign: 'center',
          fontSize: '.82em', fontWeight: 600,
        }}>
          <Icon name="eye" size={14} color="#ffb020" /> Estás como <b>espectador</b>
        </div>
      )}

      <div className="scroll pad" style={{ paddingTop: 8 }}>
        {/* PENDING — esperando aprobación del admin */}
        {isPending && (
          <PendingApprovalView roomName={room.name} accent={TUTTI_ACCENT} />
        )}

        {/* LOBBY */}
        {!isPending && phase === 'lobby' && (
          <LobbyView room={room} sortedMembers={sortedMembers} meId={user?.id}
            isOwner={isOwner} manualLetter={manualLetter} setManualLetter={setManualLetter}
            pendingMembers={pendingMembers} onApprove={approveMember}
            onStart={startRound}
            onConfigSaved={(r) => setRoom(r)} />
        )}

        {/* PLAYING — grid de inputs */}
        {!isPending && phase === 'playing' && (
          <PlayingView room={room} myAnswers={myAnswers}
            onChange={(cat, txt) => {
              setMyAnswers({ ...myAnswers, [cat]: txt });
              submitAnswer(cat, txt);
            }}
            onStop={callStop} disabled={isSpectator} />
        )}

        {/* VOTING — grilla de respuestas con switches */}
        {!isPending && phase === 'voting' && (
          <VotingView room={room} answers={answers} votes={votes}
            meId={user?.id} isOwner={isOwner} onVote={vote} onFinish={finishRound} />
        )}

        {/* RESULTS de la ronda */}
        {!isPending && phase === 'results' && (
          <ResultsView room={room} answers={answers} sortedMembers={sortedMembers}
            isOwner={isOwner} onNext={startRound} manualLetter={manualLetter}
            setManualLetter={setManualLetter} />
        )}

        {/* FINISHED — podio final */}
        {!isPending && phase === 'finished' && (
          <FinalPodium sortedMembers={sortedMembers} isOwner={isOwner} onReset={resetGame} />
        )}

        {err && <div className="error fade-up" style={{ marginTop: 14 }}>{err}</div>}
      </div>

      {/* STOP banner — overlay fullscreen */}
      {stopBanner && <StopBanner name={stopBanner.name} />}

      <ConfirmDialog
        open={confirmLeave}
        title="¿Salir de la sala?"
        message="Perderás tus puntos de esta partida."
        variant="danger"
        confirmLabel="Sí, salir"
        cancelLabel="Quedarme"
        onConfirm={async () => {
          setConfirmLeave(false);
          if (id) await tuttiApi.leave(id).catch(() => {});
          nav('/games/tutti-frutti');
        }}
        onCancel={() => setConfirmLeave(false)}
      />
    </div>
  );
}

// ============================================================================
// LOBBY
// ============================================================================
function LobbyView({
  room, sortedMembers, meId, isOwner, manualLetter, setManualLetter,
  pendingMembers, onApprove, onStart, onConfigSaved,
}: {
  room: TuttiRoomResponse;
  sortedMembers: NonNullable<TuttiRoomResponse['members']>;
  meId?: string;
  isOwner: boolean;
  manualLetter: string;
  setManualLetter: (v: string) => void;
  pendingMembers: NonNullable<TuttiRoomResponse['members']>;
  onApprove: (userId: string, approve: boolean) => void;
  onStart: () => void;
  onConfigSaved: (r: TuttiRoomResponse) => void;
}) {
  const inviteUrl = absoluteUrl(room.invite_link);
  const activeCount = sortedMembers.filter((m) => m.status !== 'spectator').length;
  const enoughPlayers = activeCount >= 3;

  // Columna izquierda — jugadores + invitación + INICIAR RONDA.
  // Pongo "Iniciar ronda" acá (no a la derecha) para que el admin tenga la
  // acción primaria al alcance sin tener que scrollear toda la config.
  const leftCol = (
    <div className="stack" style={{ gap: 14 }}>
      <div className="fade-up" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <div className="eyebrow">Jugadores</div>
        <span className="chip" style={{ padding: '4px 10px' }}>
          <Icon name="users" size={13} color="var(--text-dim)" /> {sortedMembers.length}/{room.max_players}
        </span>
      </div>

      <div className="fade-up d1" style={{ display: 'flex', gap: 14, flexWrap: 'wrap', alignItems: 'flex-start' }}>
        {sortedMembers.map((m) => (
          <PlayerChip
            key={m.user_id}
            member={m}
            adminId={room.owner_id}
            meId={meId}
            accent={TUTTI_ACCENT}
            waiting={m.status === 'spectator'}
          />
        ))}
        {sortedMembers.length < room.max_players && (
          <InviteTile accent={TUTTI_ACCENT}
            onClick={() => navigator.clipboard?.writeText(inviteUrl).catch(() => {})} />
        )}
      </div>

      <CopyInviteCard url={inviteUrl} accent={TUTTI_ACCENT} />

      {/* Pendientes de aprobación — sólo admin */}
      {isOwner && (
        <PendingMembersCard members={pendingMembers} accent={TUTTI_ACCENT} onApprove={onApprove} />
      )}

      {/* Iniciar ronda — destacado. Vive en la izquierda para estar
          siempre visible sin scrollear la configuración. */}
      {isOwner ? (
        <div className="card" style={{ padding: 16, borderColor: TUTTI_ACCENT }}>
          <div className="eyebrow" style={{ color: TUTTI_ACCENT }}>Iniciar ronda</div>
          {room.letter_mode === 'manual' ? (
            <div className="field" style={{ marginTop: 10 }}>
              <label>Elige la letra</label>
              <input className="input" value={manualLetter}
                onChange={(e) => setManualLetter(
                  e.target.value.toUpperCase().replace(/[^A-Z]/g, '').slice(0, 1)
                )}
                maxLength={1} placeholder="A" autoFocus
                style={{
                  fontSize: '2em', textAlign: 'center', fontFamily: 'var(--font-display)',
                  fontWeight: 800, letterSpacing: '.05em',
                }} />
              <div className="dim" style={{ fontSize: '.78em', marginTop: 6 }}>
                Una letra de la A a la Z
              </div>
            </div>
          ) : (
            <div className="dim" style={{ fontSize: '.85em', marginTop: 6 }}>
              La letra se elegirá aleatoriamente al iniciar.
            </div>
          )}
          <button className="btn" onClick={onStart}
            disabled={!enoughPlayers || (room.letter_mode === 'manual' && !manualLetter)}
            style={{ marginTop: 14 }}>
            <Icon name="play" size={18} color="#fff" /> Iniciar ronda
          </button>
          {!enoughPlayers && (
            <div className="dim center" style={{ fontSize: '.82em', marginTop: 8 }}>
              Faltan jugadores (mínimo 3 activos).
            </div>
          )}
        </div>
      ) : (
        <div className="card center" style={{ padding: 18 }}>
          <div className="dim">Esperando al anfitrión…</div>
        </div>
      )}
    </div>
  );

  // Columna derecha — editor de configuración (con "Eres admin"/"Solo el admin edita").
  const rightCol = (
    <div className="stack" style={{ gap: 14 }}>
      <div className="fade-up d2" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <div className="eyebrow">Configuración</div>
        {isOwner
          ? <span className="chip" style={{
              padding: '4px 10px',
              background: `color-mix(in oklab, ${TUTTI_ACCENT} 18%, transparent)`,
              color: TUTTI_ACCENT,
              borderColor: `color-mix(in oklab, ${TUTTI_ACCENT} 35%, var(--border))`,
            }}>
              Eres admin · puedes editar
            </span>
          : <span className="chip" style={{ padding: '4px 10px' }}>
              <Icon name="lock" size={12} color="var(--text-faint)" /> Solo el admin edita
            </span>}
      </div>

      <TuttiLobbyConfigEditor
        room={room}
        isOwner={isOwner}
        onSaved={(r) => onConfigSaved(r)}
      />
    </div>
  );

  return (
    <div className="wide-grid">
      <div className="wide-side">{leftCol}</div>
      <div className="wide-main">{rightCol}</div>
    </div>
  );
}

// ============================================================================
// PLAYING
// ============================================================================
function PlayingView({
  room, myAnswers, onChange, onStop, disabled,
}: {
  room: TuttiRoomResponse;
  myAnswers: Record<string, string>;
  onChange: (cat: string, txt: string) => void;
  onStop: () => void;
  disabled?: boolean;
}) {
  const allFilled = room.categories.every((c) => (myAnswers[c] ?? '').trim().length > 0);
  return (
    <div className="stack" style={{ gap: 16 }}>
      <div className="card" style={{ padding: 18, textAlign: 'center' }}>
        <div className="eyebrow">Letra</div>
        <div style={{ fontFamily: 'var(--font-display)', fontWeight: 800, fontSize: '4em',
          color: '#ffb020', textShadow: '0 0 30px color-mix(in oklab, #ffb020 50%, transparent)' }}>
          {room.current_letter ?? '?'}
        </div>
        <div className="dim" style={{ fontSize: '.85em' }}>
          Escribe una palabra que empiece con esa letra en cada categoría
        </div>
      </div>

      <div className="stack" style={{ gap: 10 }}>
        {room.categories.map((cat) => (
          <div key={cat} className="field">
            <label>{cat}</label>
            <input className="input" value={myAnswers[cat] ?? ''}
              onChange={(e) => onChange(cat, e.target.value)}
              disabled={disabled}
              placeholder={room.current_letter ? `Algo con ${room.current_letter}…` : '…'} />
          </div>
        ))}
      </div>

      <button className="btn danger" onClick={onStop} disabled={!allFilled || disabled}
        style={{ marginTop: 8, fontSize: '1.1em' }}>
        STOP!
      </button>
      {!allFilled && !disabled && (
        <div className="dim center" style={{ fontSize: '.78em' }}>
          Completa todas las categorías para poder gritar STOP
        </div>
      )}
    </div>
  );
}

// ============================================================================
// VOTING
// ============================================================================
function VotingView({
  room, answers, votes, meId, isOwner, onVote, onFinish,
}: {
  room: TuttiRoomResponse;
  answers: TuttiAnswer[];
  votes: Record<string, Record<string, boolean>>;
  meId?: string;
  isOwner: boolean;
  onVote: (answerId: string, approved: boolean) => void;
  onFinish: () => void;
}) {
  // Agrupa answers por categoría
  const byCategory = useMemo(() => {
    const m: Record<string, TuttiAnswer[]> = {};
    for (const a of answers) {
      m[a.category] = m[a.category] || [];
      m[a.category].push(a);
    }
    return m;
  }, [answers]);

  const memberById = useMemo(() => {
    const m: Record<string, NonNullable<TuttiRoomResponse['members']>[number]> = {};
    (room.members ?? []).forEach((mm) => { m[mm.user_id] = mm; });
    return m;
  }, [room]);

  // Mi voto por answer (default: aprobado true)
  const myVote = (ansId: string): boolean => {
    const v = votes[ansId]?.[meId ?? ''];
    return v === undefined ? true : v;
  };

  return (
    <div className="stack" style={{ gap: 18 }}>
      <div className="card center" style={{ padding: 14 }}>
        <div className="eyebrow">Voten</div>
        <h3 className="h2" style={{ marginTop: 4 }}>
          ¿Vale o no vale? — Letra <span style={{ color: '#ffb020' }}>{room.current_letter}</span>
        </h3>
        <div className="dim" style={{ fontSize: '.85em' }}>
          Toca el switch para descalificar una respuesta
        </div>
      </div>

      {room.categories.map((cat) => (
        <div key={cat} className="stack" style={{ gap: 8 }}>
          <div className="eyebrow">{cat}</div>
          {(byCategory[cat] ?? []).map((a) => {
            const author = memberById[a.user_id];
            const mine = a.user_id === meId;
            const approved = myVote(a.id);
            const empty = (a.text ?? '').trim() === '';
            return (
              <div key={a.id} className={'vote-row' + (approved ? '' : ' rejected') + (empty ? ' empty' : '')}>
                <div className="vote-row-author">
                  {author && (
                    <Avatar char={author.avatar_char} color={author.avatar_color} bg={author.avatar_bg}
                      size={28} name={author.name} />
                  )}
                  <span>{mine ? 'Tú' : author?.name ?? '?'}</span>
                </div>
                <div className="vote-row-text">
                  {empty ? <span className="dim">(vacío)</span> : a.text}
                  {!approved && !empty && (
                    <Icon name="close" size={18} color="var(--bad)" stroke={3} />
                  )}
                </div>
                {!mine && !empty && (
                  <Switch on={approved} onChange={(v) => onVote(a.id, v)} />
                )}
              </div>
            );
          })}
        </div>
      ))}

      {isOwner && (
        <button className="btn" onClick={onFinish} style={{ marginTop: 8 }}>
          <Icon name="check" size={18} color="#fff" stroke={3} /> Cerrar votación y dar puntos
        </button>
      )}

      <style>{`
        .vote-row {
          display:flex; align-items:center; gap:10px;
          background:color-mix(in oklab, var(--ok) 14%, var(--surface-2));
          border:1px solid color-mix(in oklab, var(--ok) 30%, var(--border));
          border-radius:10px; padding:10px 12px;
          transition:background .2s ease, border-color .2s ease, opacity .2s ease;
        }
        .vote-row.rejected {
          background:color-mix(in oklab, var(--bad) 14%, var(--surface-2));
          border-color:color-mix(in oklab, var(--bad) 35%, var(--border));
        }
        .vote-row.empty {
          background:var(--surface-2);
          border-color:var(--border);
          opacity:.65;
        }
        .vote-row-author {
          display:flex; align-items:center; gap:6px;
          font-size:.82em; font-weight:600; min-width:90px;
        }
        .vote-row-text {
          flex:1; display:flex; align-items:center; gap:8px;
          font-weight:700;
        }
      `}</style>
    </div>
  );
}

function Switch({ on, onChange }: { on: boolean; onChange: (v: boolean) => void }) {
  return (
    <button type="button" onClick={() => onChange(!on)}
      style={{
        width: 44, height: 26, borderRadius: 999, border: 0, cursor: 'pointer',
        background: on ? 'var(--ok)' : 'color-mix(in oklab, var(--bad) 70%, transparent)',
        position: 'relative', transition: 'background .2s ease',
      }}
      aria-pressed={on} aria-label={on ? 'Aprobada' : 'Rechazada'}>
      <div style={{
        position: 'absolute', top: 2, left: on ? 20 : 2,
        width: 22, height: 22, borderRadius: '50%', background: '#fff',
        transition: 'left .2s ease',
      }} />
    </button>
  );
}

// ============================================================================
// RESULTS de la ronda (no final)
// ============================================================================
function ResultsView({
  room, answers, sortedMembers, isOwner, onNext, manualLetter, setManualLetter,
}: {
  room: TuttiRoomResponse;
  answers: TuttiAnswer[];
  sortedMembers: NonNullable<TuttiRoomResponse['members']>;
  isOwner: boolean;
  onNext: () => void;
  manualLetter: string;
  setManualLetter: (v: string) => void;
}) {
  const memberById = useMemo(() => {
    const m: Record<string, NonNullable<TuttiRoomResponse['members']>[number]> = {};
    (room.members ?? []).forEach((mm) => { m[mm.user_id] = mm; });
    return m;
  }, [room]);

  // Puntos ganados en esta ronda por usuario
  const roundPoints = useMemo(() => {
    const m: Record<string, number> = {};
    for (const a of answers) {
      m[a.user_id] = (m[a.user_id] ?? 0) + a.points;
    }
    return m;
  }, [answers]);

  return (
    <div className="stack" style={{ gap: 16 }}>
      <div className="card center" style={{ padding: 16 }}>
        <div className="eyebrow">Ronda {room.current_round} de {room.total_rounds}</div>
        <div style={{ fontFamily: 'var(--font-display)', fontWeight: 800, fontSize: '2em', color: '#ffb020' }}>
          +{Math.max(0, ...Object.values(roundPoints))} max
        </div>
      </div>

      <div className="stack" style={{ gap: 8 }}>
        {sortedMembers.map((m, i) => (
          <div key={m.user_id} className="card" style={{ display: 'flex', alignItems: 'center', gap: 12, padding: 10 }}>
            <div style={{
              width: 28, height: 28, borderRadius: 8, background: 'var(--surface-3)',
              display: 'grid', placeItems: 'center', fontWeight: 800, fontSize: '.8em',
            }}>{i + 1}</div>
            <Avatar char={m.avatar_char} color={m.avatar_color} bg={m.avatar_bg} size={36} name={m.name} />
            <div style={{ flex: 1, fontWeight: 700 }}>{m.name}</div>
            <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'flex-end' }}>
              <div style={{ fontFamily: 'var(--font-display)', fontWeight: 800, color: '#ffb020' }}>
                {m.score} pts
              </div>
              {roundPoints[m.user_id] > 0 && (
                <div className="dim" style={{ fontSize: '.7em' }}>+{roundPoints[m.user_id]} esta ronda</div>
              )}
            </div>
          </div>
        ))}
      </div>

      {/* Respuestas de la ronda (recap) */}
      <details>
        <summary style={{ cursor: 'pointer', fontWeight: 700, padding: 8 }}>Ver respuestas</summary>
        <div className="stack" style={{ gap: 8, marginTop: 8 }}>
          {room.categories.map((cat) => (
            <div key={cat}>
              <div className="eyebrow" style={{ marginBottom: 4 }}>{cat}</div>
              {answers.filter((a) => a.category === cat).map((a) => {
                const author = memberById[a.user_id];
                const ok = a.points > 0;
                return (
                  <div key={a.id} style={{
                    display: 'flex', gap: 8, padding: '6px 10px', alignItems: 'center',
                    background: ok ? 'color-mix(in oklab, var(--ok) 10%, var(--surface-2))' : 'var(--surface-2)',
                    border: '1px solid var(--border)', borderRadius: 8, marginBottom: 4,
                  }}>
                    <span style={{ fontSize: '.78em', fontWeight: 600, minWidth: 80 }}>{author?.name ?? '?'}</span>
                    <span style={{ flex: 1, fontWeight: 700 }}>{a.text || <span className="dim">(vacío)</span>}</span>
                    <span style={{ fontFamily: 'var(--font-display)', fontWeight: 700, color: ok ? 'var(--ok)' : 'var(--text-faint)' }}>
                      +{a.points}
                    </span>
                  </div>
                );
              })}
            </div>
          ))}
        </div>
      </details>

      {isOwner && (
        <>
          {room.letter_mode === 'manual' && (
            <div className="field">
              <label>Letra de la próxima ronda</label>
              <input className="input" value={manualLetter}
                onChange={(e) => setManualLetter(e.target.value.toUpperCase().slice(0, 1))}
                maxLength={1} placeholder="B" />
            </div>
          )}
          <button className="btn" onClick={onNext}
            disabled={room.letter_mode === 'manual' && !manualLetter}>
            <Icon name="play" size={18} color="#fff" /> Siguiente ronda
          </button>
        </>
      )}
    </div>
  );
}

// ============================================================================
// FINAL PODIUM
// ============================================================================
function FinalPodium({
  sortedMembers, isOwner, onReset,
}: {
  sortedMembers: NonNullable<TuttiRoomResponse['members']>;
  isOwner: boolean;
  onReset: () => void;
}) {
  const top3 = sortedMembers.slice(0, 3);
  const rest = sortedMembers.slice(3);
  const COLORS = ['#fbbf24', '#a3a3a3', '#cd7f32']; // oro, plata, bronce
  const HEIGHTS = [180, 130, 100];

  return (
    <div className="stack" style={{ gap: 18 }}>
      <div className="card center" style={{ padding: 18 }}>
        <div className="eyebrow">¡PARTIDA TERMINADA!</div>
        <h2 className="h2" style={{ marginTop: 6, fontSize: '2em' }}>
          🏆 Resultados
        </h2>
      </div>

      {/* Podio top 3 */}
      <div className="podium">
        {/* Reorden visual: 2do | 1ro | 3ro */}
        {[1, 0, 2].map((rankIdx) => {
          const m = top3[rankIdx];
          if (!m) return <div key={rankIdx} className="podium-slot" />;
          const h = HEIGHTS[rankIdx];
          const color = COLORS[rankIdx];
          return (
            <div key={m.user_id} className="podium-slot">
              <div className="podium-avatar" style={{ filter: `drop-shadow(0 0 16px ${color}88)` }}>
                <Avatar char={m.avatar_char || 'blob'} color={m.avatar_color || '#fff'}
                  bg={m.avatar_bg || '#7c5cff'} size={rankIdx === 0 ? 78 : 64} name={m.name}
                  ring={true} />
              </div>
              <div className="podium-name">{m.name}</div>
              <div className="podium-score" style={{ color }}>{m.score} pts</div>
              <div className="podium-block" style={{ height: h, background: `linear-gradient(180deg, ${color}, color-mix(in oklab, ${color} 50%, #000))` }}>
                <div className="podium-rank">{rankIdx + 1}</div>
              </div>
            </div>
          );
        })}
      </div>

      {rest.length > 0 && (
        <div className="stack" style={{ gap: 8 }}>
          <div className="eyebrow">Resto</div>
          {rest.map((m, i) => (
            <div key={m.user_id} className="card" style={{ display: 'flex', alignItems: 'center', gap: 12, padding: 10 }}>
              <div style={{ width: 28, height: 28, borderRadius: 8, background: 'var(--surface-3)',
                display: 'grid', placeItems: 'center', fontWeight: 800, fontSize: '.8em' }}>{i + 4}</div>
              <Avatar char={m.avatar_char} color={m.avatar_color} bg={m.avatar_bg} size={36} name={m.name} />
              <div style={{ flex: 1, fontWeight: 700 }}>{m.name}</div>
              <div style={{ fontFamily: 'var(--font-display)', fontWeight: 800, color: '#ffb020' }}>
                {m.score} pts
              </div>
            </div>
          ))}
        </div>
      )}

      {isOwner && (
        <button className="btn" onClick={onReset} style={{ marginTop: 12 }}>
          <Icon name="play" size={18} color="#fff" /> Jugar otra vez
        </button>
      )}

      <style>{`
        .podium {
          display:grid; grid-template-columns:1fr 1fr 1fr; gap:10px;
          align-items:end; padding:20px 0;
        }
        .podium-slot {
          display:flex; flex-direction:column; align-items:center; gap:6px;
        }
        .podium-avatar { animation: podiumIn .6s cubic-bezier(.3,1.4,.5,1) both; }
        .podium-name { font-weight:700; font-size:.9em; text-align:center; }
        .podium-score { font-family:var(--font-display); font-weight:800; font-size:1.05em; }
        .podium-block {
          width:100%; border-radius:12px 12px 0 0;
          display:grid; place-items:center;
          color:#1a1a1a; font-family:var(--font-display); font-weight:900; font-size:2em;
          animation: podiumGrow .6s ease-out .2s both;
          transform-origin:bottom;
        }
        .podium-rank { color:rgba(0,0,0,.7); }
        @keyframes podiumIn { from { opacity:0; transform:translateY(-12px); } to { opacity:1; transform:none; } }
        @keyframes podiumGrow { from { transform:scaleY(0); } to { transform:scaleY(1); } }
      `}</style>
    </div>
  );
}

// ============================================================================
// STOP BANNER — overlay fullscreen
// ============================================================================
function StopBanner({ name }: { name?: string }) {
  return (
    <div className="stop-overlay">
      <div className="stop-bg" />
      <div className="stop-content">
        <div className="stop-word">STOP!</div>
        {name && <div className="stop-by">por {name}</div>}
      </div>
      <style>{`
        .stop-overlay {
          position:fixed; inset:0; z-index:90;
          display:grid; place-items:center;
          animation: stopFade .2s ease-out both;
        }
        .stop-bg {
          position:absolute; inset:0;
          background:radial-gradient(ellipse at center, #ff6b6b 0%, #2a0a0a 70%, #000 100%);
        }
        .stop-content {
          position:relative;
          text-align:center;
          animation: stopPop .25s cubic-bezier(.3,1.4,.5,1) both;
        }
        .stop-word {
          font-family:var(--font-display); font-weight:900;
          font-size:clamp(5em, 18vw, 14em);
          color:#fff; letter-spacing:-.04em; line-height:1;
          text-shadow:0 8px 30px rgba(0,0,0,.5);
        }
        .stop-by {
          margin-top:14px; color:rgba(255,255,255,.85);
          font-size:1.2em; font-weight:600;
        }
        @keyframes stopFade { from { opacity:0; } to { opacity:1; } }
        @keyframes stopPop {
          from { opacity:0; transform:scale(.5) rotate(-6deg); }
          to   { opacity:1; transform:none; }
        }
      `}</style>
    </div>
  );
}
