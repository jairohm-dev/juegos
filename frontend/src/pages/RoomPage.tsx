import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { roomsApi } from '@/api/endpoints';
import type { ChatMessage, MemberDTO, RoomResponse, RoomHistoryResponse } from '@/api/types';
import { useAuthStore } from '@/state/auth';
import { RoomSocket, WSEvent } from '@/api/ws';
import { Avatar, Icon } from '@/components/Avatar';
import { UserBadge } from '@/components/UserBadge';
import { Countdown } from '@/components/Countdown';
import { RoleCard } from '@/components/RoleCard';
import { ChatPanel } from '@/components/ChatPanel';
import { RoomConfigEditor, RoomConfigValue } from '@/components/RoomConfigEditor';
import { RoomConfigSummary } from '@/components/RoomConfigSummary';
import { EarlyVotingRequest } from '@/components/EarlyVotingRequest';
import { absoluteUrl } from '@/api/url';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { EndGameOverlay } from '@/components/EndGameOverlay';
import { PlayerChip as SharedPlayerChip } from '@/components/PlayerChip';
import { InviteTile as SharedInviteTile } from '@/components/InviteTile';
import { CopyInviteCard } from '@/components/CopyInviteCard';
import { PendingMembersCard } from '@/components/PendingMembersCard';

interface RoleInfo {
  round_id: string;
  role: 'crew' | 'impostor';
  word?: string;
  hint_first?: string;
  hint_length?: number;
  category?: string;
  // Pistas específicas de la palabra (impostor only). Vienen del backend
  // ya elegidas aleatoriamente (2-3 frases descriptivas).
  word_hints?: string[];
}

interface RoundResult {
  impostors_won: boolean;
  total_pot_usd: number;
  house_fee_usd: number;
  payouts: Record<string, number>;
}

type Phase =
  | 'lobby'        // esperando jugadores
  | 'starting'     // animación 3-2-1 (overlay)
  | 'reveal'       // carta a girar — pantalla completa
  | 'discussion'   // carta arriba + chat — pantalla completa
  | 'extension'    // tras última discusión: ¿otra ronda o votar? (10s)
  | 'voting'       // votación — pantalla completa
  | 'finished';    // resultados — pantalla completa

export function RoomPage() {
  const { id } = useParams<{ id: string }>();
  const nav = useNavigate();
  const user = useAuthStore((s) => s.user);

  const [room, setRoom] = useState<RoomResponse | null>(null);
  const [phase, setPhase] = useState<Phase>('lobby');
  const [role, setRole] = useState<RoleInfo | null>(null);
  const [revealed, setRevealed] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [currentTurnId, setCurrentTurnId] = useState<string | null>(null);
  const [discussionRound, setDiscussionRound] = useState(1);
  const [typing, setTyping] = useState<Set<string>>(new Set());
  const [result, setResult] = useState<RoundResult | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  // Solicitud de "votar ahora" del admin.
  interface EarlyVoting {
    requestedBy: string;
    accepts: number;
    rejects: number;
    total: number;
    threshold: number;
    myAnswer: boolean | null;
  }
  const [earlyVoting, setEarlyVoting] = useState<EarlyVoting | null>(null);
  const [earlyVotingBusy, setEarlyVotingBusy] = useState(false);

  // Confirm de salida
  const [confirmLeave, setConfirmLeave] = useState(false);
  // Jugadores con el WS caído en medio de partida. NO están fuera de la sala
  // (siguen en la lista) — se muestran con avatar opaco y badge "desconectado".
  // El backend les da 60s para reconectar antes de aplicar la lógica de salida.
  const [offlineIds, setOfflineIds] = useState<Set<string>>(new Set());
  // Estado de votación en tiempo real. counts: target_id -> n.
  // votesByVoter: voter_id -> target_id (de ahí saco mi voto actual).
  const [voteCounts, setVoteCounts] = useState<Record<string, number>>({});
  const [votesByVoter, setVotesByVoter] = useState<Record<string, string>>({});
  // Countdown de auto-finalización: cuando el servidor lanza voting_countdown_started
  // recibimos endsAt absoluto (en ms del cliente). null si no hay countdown activo.
  const [voteCountdownEndsAt, setVoteCountdownEndsAt] = useState<number | null>(null);
  // Contador para forzar refetch del panel de historial tras cada ronda
  // terminada. RoundHistoryPanel lo usa en su useEffect dep.
  const [historyRefreshKey, setHistoryRefreshKey] = useState(0);
  // Estado del "extension poll" — entre fin de discusión y votación.
  // null cuando no hay poll activo. endsAt es timestamp absoluto.
  const [extensionPoll, setExtensionPoll] = useState<null | {
    endsAt: number;
    extendVotes: number;
    voteNowVotes: number;
    totalVoters: number;
    myVote: boolean | null; // null = no he votado
    extensionsUsed: number;
    maxExtensions: number;
  }>(null);

  const wsRef = useRef<RoomSocket | null>(null);

  const isOwner = !!user && !!room && user.id === room.owner_id;
  // Soy espectador si mi miembro tiene status 'spectator'.
  const myMember = room?.members?.find((m) => m.user_id === user?.id);
  const isSpectator = myMember?.status === 'spectator';
  const currentRoundId = role?.round_id ?? null;
  const totalRounds = room?.discussion_rounds ?? 2;

  const showToast = (msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast((t) => (t === msg ? null : t)), 2200);
  };

  const reload = async () => {
    if (!id) return;
    try {
      const r = await roomsApi.get(id);
      if (r.status === 'cancelled') {
        setErr('Esta sala ya se cerró.');
        window.setTimeout(() => nav('/', { replace: true }), 1500);
        return;
      }
      setRoom(r);
    } catch (e: any) {
      if (e?.code === 'not_found') {
        setErr('Esta sala no existe o ya se cerró.');
        window.setTimeout(() => nav('/', { replace: true }), 1500);
      } else {
        setErr(e?.message ?? 'Error');
      }
    }
  };

  useEffect(() => {
    if (!id) return;
    void reload();
    const ws = new RoomSocket(id);
    ws.connect();
    wsRef.current = ws;
    const off = ws.on((evt) => onEvent(evt));
    return () => { off(); ws.close(); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const onEvent = (evt: WSEvent) => {
    const p = evt.payload || {};
    switch (evt.type) {
      case 'player_joined':
        if (p.name && p.name !== user?.name) {
          // El backend setea reason='reconnected' cuando un miembro `left`
          // recuperó conexión (volvió el internet). Mensaje más natural.
          const reason = (p as { reason?: string }).reason;
          showToast(reason === 'reconnected' ? `${p.name} volvió` : `${p.name} se unió`);
        }
        void reload();
        break;
      case 'approval_pending':
        if (p.name && isOwner) showToast(`${p.name} quiere entrar`);
        void reload();
        break;
      case 'approved':
        showToast('¡Aprobado!');
        void reload();
        break;
      case 'rejected':
        showToast('Tu acceso fue rechazado');
        break;
      case 'player_left':
        if (p.name) showToast(`${p.name} salió`);
        setOfflineIds((prev) => {
          if (!p.user_id || !prev.has(p.user_id)) return prev;
          const n = new Set(prev); n.delete(p.user_id); return n;
        });
        void reload();
        break;
      case 'player_disconnected':
        // Desconexión durante partida. NO sale de la lista — sólo se marca
        // offline. El backend espera 60s antes de aplicar la salida real.
        if (p.user_id) {
          setOfflineIds((prev) => {
            const n = new Set(prev); n.add(p.user_id); return n;
          });
        }
        if (p.name && p.name !== user?.name) showToast(`${p.name} se desconectó (esperando…)`);
        break;
      case 'player_reconnected':
        if (p.user_id) {
          setOfflineIds((prev) => {
            if (!prev.has(p.user_id)) return prev;
            const n = new Set(prev); n.delete(p.user_id); return n;
          });
        }
        if (p.name && p.name !== user?.name) showToast(`${p.name} volvió`);
        break;
      case 'round_started':
        // Reset estado de la ronda
        setMessages([]); setResult(null); setRevealed(false);
        setTyping(new Set());
        setVoteCounts({}); setVotesByVoter({}); setVoteCountdownEndsAt(null);
        setExtensionPoll(null);
        // Sólo cambia la fase si veníamos del lobby (los demás jugadores).
        // El owner ya cambió de fase optimisticamente.
        setPhase((prev) => (prev === 'lobby' ? 'starting' : prev));
        break;
      case 'role_assigned':
        setRole({ round_id: p.round_id ?? '', ...p });
        break;
      case 'turn_changed':
        setCurrentTurnId(p.user_id);
        if (p.discussion_round) setDiscussionRound(p.discussion_round);
        // No saltamos automáticamente desde reveal a discussion: cada jugador
        // debe girar su carta primero. Sí saltamos si ya estábamos en discusión
        // (cambio de turno normal).
        break;
      case 'clue_submitted':
        setMessages((prev) => [...prev, {
          id: p.id, user_id: p.user_id, name: p.name,
          avatar_char: p.avatar_char, avatar_bg: p.avatar_bg, avatar_color: p.avatar_color,
          discussion_round: p.discussion_round, content: p.content, created_at: p.created_at,
        }]);
        setTyping((prev) => { const n = new Set(prev); n.delete(p.user_id); return n; });
        break;
      case 'typing':
        setTyping((prev) => {
          const n = new Set(prev);
          if (p.is_typing) n.add(p.user_id); else n.delete(p.user_id);
          return n;
        });
        break;
      case 'voting_requested':
        setEarlyVoting({
          requestedBy: p.requested_by,
          accepts: p.accepts ?? 1,
          rejects: p.rejects ?? 0,
          total: p.total,
          threshold: p.threshold,
          // El admin que la pidió ya votó SI automáticamente.
          myAnswer: p.requested_by === user?.id ? true : null,
        });
        break;
      case 'voting_request_vote':
        setEarlyVoting((cur) => cur ? {
          ...cur,
          accepts: p.accepts,
          rejects: p.rejects,
          total: p.total,
          threshold: p.threshold,
          myAnswer: p.user_id === user?.id ? p.accept : cur.myAnswer,
        } : cur);
        break;
      case 'voting_request_cancelled':
        setEarlyVoting(null);
        showToast('La mayoría prefirió seguir discutiendo');
        break;
      case 'voting_started':
        setEarlyVoting(null); // por si vino del request
        setExtensionPoll(null);
        setPhase('voting');
        showToast('¡Hora de votar!');
        break;
      case 'extension_poll_started':
        setExtensionPoll({
          endsAt: Date.now() + (p.duration_ms ?? 10000),
          extendVotes: 0,
          voteNowVotes: 0,
          totalVoters: 0,
          myVote: null,
          extensionsUsed: p.extensions_used ?? 0,
          maxExtensions: p.max_extensions ?? 2,
        });
        setPhase('extension');
        break;
      case 'extension_poll_vote':
        setExtensionPoll((prev) => prev ? {
          ...prev,
          extendVotes: p.extend_votes ?? prev.extendVotes,
          voteNowVotes: p.vote_now_votes ?? prev.voteNowVotes,
          totalVoters: p.total_voters ?? prev.totalVoters,
        } : prev);
        break;
      case 'extension_poll_resolved':
        // El server seguidamente broadcastea voting_started o turn_changed.
        // Acá sólo limpiamos el poll y dejamos que el evento siguiente cambie
        // de fase. Mostramos un toast para que el usuario sepa qué decidió la
        // mayoría.
        if (p.extended) {
          showToast('¡Una ronda más!');
          setPhase('discussion');
        } else {
          showToast('Vamos a votar');
        }
        setExtensionPoll(null);
        break;
      case 'vote_cast':
        // El backend nos manda snapshot completo: counts por candidato y
        // voto de cada votante. Cada cambio resetea el countdown si estaba
        // corriendo (lo cancela vía voting_countdown_cancelled separadamente).
        if (p.counts)         setVoteCounts(p.counts as Record<string, number>);
        if (p.votes_by_voter) setVotesByVoter(p.votes_by_voter as Record<string, string>);
        break;
      case 'voting_countdown_started':
        // Servidor avisa: si nadie cambia en {duration_ms}, se cierra solo.
        // Guardamos el momento exacto en que termina para que cada cliente
        // calcule su propia cuenta regresiva (más fiel que recibir ticks).
        setVoteCountdownEndsAt(Date.now() + (p.duration_ms ?? 10000));
        break;
      case 'voting_countdown_cancelled':
        setVoteCountdownEndsAt(null);
        break;
      case 'round_finished':
        setResult({
          impostors_won: p.impostors_won,
          total_pot_usd: p.total_pot_usd ?? 0,
          house_fee_usd: p.house_fee_usd ?? 0,
          payouts: p.payouts ?? {},
        });
        setPhase('finished');
        setVoteCountdownEndsAt(null);
        setHistoryRefreshKey((k) => k + 1);
        if (p.reason === 'impostor_disconnected') {
          showToast('El impostor se desconectó — ¡ganó la tripulación!');
        } else if (p.reason === 'too_few_players') {
          showToast('Se desconectaron jugadores — la partida termina');
        }
        // SIEMPRE volvemos al lobby tras unos segundos de pantalla de
        // resultado. El backend ahora marca la sala como `lobby` también
        // en el flujo normal (no sólo en reverts forzados), así que se
        // puede jugar otra ronda sin recargar.
        window.setTimeout(() => {
          setPhase('lobby');
          setRole(null);
          setMessages([]);
          setCurrentTurnId(null);
          setDiscussionRound(1);
          setTyping(new Set());
          setEarlyVoting(null);
          setVoteCounts({});
          setVotesByVoter({});
          void reload();
        }, 5000);
        break;
      case 'admin_changed':
        showToast(`${p.name || 'Alguien'} es el nuevo anfitrión`);
        void reload();
        break;
      case 'room_cancelled':
        showToast('La sala se cerró: nadie quedó conectado');
        window.setTimeout(() => nav('/', { replace: true }), 1500);
        break;
      case 'room_updated':
        // El admin cambió la configuración: actualizamos la sala completa.
        if (p && p.id) {
          setRoom(p as RoomResponse);
          if (user?.id !== p.owner_id) showToast('El anfitrión cambió la configuración');
        } else {
          void reload();
        }
        break;
      case 'user_updated':
        // Alguien (no necesariamente yo) actualizó su perfil. Aplicamos los
        // cambios al miembro correspondiente en la lista, sin recargar todo.
        setRoom((cur) => {
          if (!cur) return cur;
          const updated = (cur.members ?? []).map((m) =>
            m.user_id === p.user_id
              ? { ...m,
                  name:         p.name        ?? m.name,
                  avatar_char:  p.avatar_char ?? m.avatar_char,
                  avatar_bg:    p.avatar_bg   ?? m.avatar_bg,
                  avatar_color: p.avatar_color ?? m.avatar_color,
                }
              : m
          );
          return { ...cur, members: updated };
        });
        break;
    }
  };

  // Al marcar "Estoy listo", el jugador pasa a la discusión. El backend ya
  // determinó el turno cuando se inició la ronda — el chat se desbloqueará
  // solo para el jugador en turno.
  useEffect(() => {
    if (revealed && phase === 'reveal') {
      setPhase('discussion');
    }
  }, [revealed, phase]);

  // Carga historial al entrar a discusión.
  useEffect(() => {
    if (phase === 'discussion' && currentRoundId && messages.length === 0) {
      roomsApi.messages(id!, currentRoundId).then((rows) => {
        setMessages((rows as any) ?? []);
      }).catch(() => {});
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [phase, currentRoundId]);

  const approved = useMemo(() => {
    // Incluimos también spectators porque queremos mostrarlos en la lista
    // con opacidad (están "esperando" la siguiente ronda). El render decide
    // qué styling aplicar; el voto los excluye explícitamente.
    const list = (room?.members ?? []).filter(
      (m) => m.status === 'approved' || m.status === 'playing' || m.status === 'spectator'
    );
    const ownerId = room?.owner_id;
    if (!ownerId) return list;
    // Sort estable: admin primero, el resto conserva su orden (joined_at).
    return [...list].sort(
      (a, b) => (b.user_id === ownerId ? 1 : 0) - (a.user_id === ownerId ? 1 : 0),
    );
  }, [room]);
  // IDs de espectadores — la UI los marca con opacidad/badge para distinguirlos.
  const spectatorIds = useMemo(() => {
    const s = new Set<string>();
    (room?.members ?? []).forEach((m) => {
      if (m.status === 'spectator') s.add(m.user_id);
    });
    return s;
  }, [room]);
  const pending = useMemo(
    () => (room?.members ?? []).filter((m) => m.status === 'pending'),
    [room],
  );

  // ============ Acciones ============
  const start = async () => {
    if (!id) return;
    // Feedback optimista: el owner ve countdown ya.
    setPhase('starting');
    setErr(null);
    try {
      await roomsApi.start(id);
    } catch (e: any) {
      setErr(e.message);
      setPhase('lobby'); // revertir si falló
    }
  };

  const sendClue = async (text: string) => {
    if (!id || !currentRoundId) return;
    try { await roomsApi.clue(id, currentRoundId, text); } catch (e: any) { setErr(e.message); }
  };
  const onTypingChange = (isTyping: boolean) => {
    if (!id) return;
    void roomsApi.typing(id, isTyping).catch(() => {});
  };
  const vote = async (target: string) => {
    if (!id || !currentRoundId || !user) return;
    try {
      // Si hago click en el candidato que YA elegí → desmarco.
      // Si hago click en otro → cambio el voto (el server hace ON CONFLICT UPDATE).
      const myCurrentTarget = votesByVoter[user.id];
      if (myCurrentTarget === target) {
        await roomsApi.unvote(id, currentRoundId);
      } else {
        await roomsApi.vote(id, currentRoundId, target);
      }
    } catch (e: any) {
      setErr(e.message);
    }
  };
  const finish = async () => {
    if (!id || !currentRoundId) return;
    try { await roomsApi.finish(id, currentRoundId); } catch (e: any) { setErr(e.message); }
  };
  const approve = async (uid: string, ok: boolean) => {
    if (!id) return;
    try { await roomsApi.approve(id, uid, ok); } catch (e: any) { setErr(e.message); }
  };

  const requestEarlyVoting = async () => {
    if (!id || !currentRoundId) return;
    try { await roomsApi.requestVoting(id, currentRoundId); }
    catch (e: any) { setErr(e?.message ?? 'No se pudo solicitar votación'); }
  };

  // Voto del jugador en el extension poll: true = quiere otra ronda, false = ir a votar.
  // Optimista: marcamos myVote en el state aunque el server aún no confirme.
  const voteExtension = async (extend: boolean) => {
    if (!id || !currentRoundId || !extensionPoll) return;
    setExtensionPoll((prev) => prev ? { ...prev, myVote: extend } : prev);
    try {
      await roomsApi.voteExtension(id, currentRoundId, extend);
    } catch (e: any) {
      setErr(e?.message ?? 'No se pudo votar');
      // Rollback del optimista.
      setExtensionPoll((prev) => prev ? { ...prev, myVote: null } : prev);
    }
  };

  const answerEarlyVoting = async (accept: boolean) => {
    if (!id || !currentRoundId || earlyVotingBusy) return;
    setEarlyVotingBusy(true);
    try {
      await roomsApi.answerVoting(id, currentRoundId, accept);
    } catch (e: any) {
      setErr(e?.message ?? 'No se pudo enviar respuesta');
    } finally {
      setEarlyVotingBusy(false);
    }
  };

  if (!room) return (
    <div className="screen pad" style={{ justifyContent: 'center', textAlign: 'center' }}>
      <p className="dim">Cargando sala…</p>
    </div>
  );

  // En lobby + starting: vista de lobby (strip de jugadores grande, invitar, etc).
  // En reveal/discussion/voting/finished: vista de juego (compact bar arriba + game UI).
  const inGame = phase === 'reveal' || phase === 'discussion' || phase === 'extension' || phase === 'voting' || phase === 'finished';

  return (
    <div className="screen">
      <div className="topbar" style={{ gap: 8 }}>
        <button className="icon-btn" onClick={() => setConfirmLeave(true)} aria-label="Salir"><Icon name="back" size={20} /></button>
        <div className="title" style={{ fontSize: '1em' }}>{room.name}</div>
        <CopyCode code={room.code} />
        <UserBadge size={28} showName={false} />
      </div>

      {isSpectator && (
        <div style={{
          padding: '8px 16px', background: 'color-mix(in oklab, var(--accent) 14%, transparent)',
          borderBottom: '1px solid var(--border)', textAlign: 'center',
          fontSize: '.82em', fontWeight: 600, color: 'var(--text)',
        }}>
          <Icon name="eye" size={14} color="var(--accent)" />
          {' '}
          {phase === 'lobby'
            ? <>Estás como <b>espectador</b> — verás la partida sin participar</>
            : <>Están jugando — espera a que termine la ronda y jugarás la próxima</>}
        </div>
      )}

      <div className="scroll pad" style={{ paddingTop: 8 }}>
        {inGame ? (
          <GameView
            room={room}
            phase={phase}
            members={approved}
            currentTurnId={currentTurnId}
            discussionRound={discussionRound}
            totalRounds={totalRounds}
            meId={user?.id}
            isOwner={isOwner}
            role={role}
            revealed={revealed}
            setRevealed={setRevealed}
            messages={messages}
            typing={typing}
            result={result}
            err={err}
            onSendClue={sendClue}
            onTypingChange={onTypingChange}
            onVote={vote}
            onFinish={finish}
            onStartNext={start}
            onRequestVoting={requestEarlyVoting}
            earlyVotingActive={!!earlyVoting}
            offlineIds={offlineIds}
            voteCounts={voteCounts}
            myVoteTarget={user ? votesByVoter[user.id] : undefined}
            voteCountdownEndsAt={voteCountdownEndsAt}
            extensionPoll={extensionPoll}
            onVoteExtension={voteExtension}
            spectatorIds={spectatorIds}
          />
        ) : (
          <LobbyView
            room={room}
            approved={approved}
            pending={pending}
            meId={user?.id}
            isOwner={isOwner}
            onApprove={approve}
            onConfigSaved={(r) => { setRoom(r); showToast('Configuración guardada'); }}
            onCopyInvite={() => navigator.clipboard?.writeText(absoluteUrl(room.invite_link))
              .then(() => showToast('Link copiado'))
              .catch(() => {})}
            err={err}
            offlineIds={offlineIds}
            spectatorIds={spectatorIds}
            historyRefreshKey={historyRefreshKey}
          />
        )}
      </div>

      {/* Footer de acción según fase */}
      {!inGame && (
        <div className="pad" style={{ borderTop: '1px solid var(--border)', background: 'var(--bg-1)' }}>
          {phase === 'lobby' && isOwner && (
            <button className="btn" disabled={approved.length < 3} onClick={start}>
              <Icon name="play" size={18} color="#fff" />
              {approved.length < 3 ? `Faltan ${3 - approved.length} jugador(es)` : 'Empezar partida'}
            </button>
          )}
          {phase === 'lobby' && !isOwner && (
            <button className="btn ghost" disabled style={{ opacity: .7 }}>
              <span className="waitdots">Esperando al anfitrión</span>
            </button>
          )}
          {phase === 'starting' && (
            <button className="btn" disabled style={{ opacity: .7 }}>
              <span className="waitdots">Empezando</span>
            </button>
          )}
        </div>
      )}

      {/* Countdown overlay durante starting */}
      {phase === 'starting' && (
        <Countdown onComplete={() => setPhase('reveal')} from={3} />
      )}

      {/* Modal de solicitud de votación adelantada */}
      {earlyVoting && (
        <EarlyVotingRequest
          requestedBy={approved.find((m) => m.user_id === earlyVoting.requestedBy)}
          meId={user?.id}
          accepts={earlyVoting.accepts}
          rejects={earlyVoting.rejects}
          total={earlyVoting.total}
          threshold={earlyVoting.threshold}
          myAnswer={earlyVoting.myAnswer}
          canAnswer={!!user && approved.some((m) => m.user_id === user.id)}
          busy={earlyVotingBusy}
          onAnswer={answerEarlyVoting}
        />
      )}

      {toast && <div className="toast">{toast}</div>}

      {/* Overlay de fin de partida — fullscreen con lluvia. Se monta sólo
          cuando hay resultado en fase 'finished'. Tras 5s la lógica de
          round_finished vuelve la fase a 'lobby' y este overlay desmonta. */}
      {phase === 'finished' && result && (() => {
        const userWon = role
          ? (role.role === 'impostor' ? result.impostors_won : !result.impostors_won)
          : null; // spectator
        const title  = result.impostors_won ? '¡Ganó el impostor!' : '¡Ganó la tripulación!';
        const subtitle = userWon === null
          ? 'Veías la partida'
          : userWon ? 'Buena jugada' : 'Mejor suerte la próxima';
        return <EndGameOverlay won={userWon} title={title} subtitle={subtitle} />;
      })()}

      <ConfirmDialog
        open={confirmLeave}
        title={isOwner ? '¿Salir de la sala?' : '¿Salir?'}
        message={
          isOwner
            ? 'Eres el anfitrión. Si sales, la administración pasará al jugador más antiguo. Podrás recuperarla si vuelves a entrar.'
            : 'Saldrás de la sala y dejarás de recibir actualizaciones.'
        }
        variant="danger"
        confirmLabel="Sí, salir"
        cancelLabel="Quedarme"
        onConfirm={async () => {
          setConfirmLeave(false);
          // Notifica al server PRIMERO para que marque status='left' y
          // broadcastee player_left a los demás antes de cerrar el WS.
          if (id) await roomsApi.leave(id).catch(() => {});
          nav('/games/impostor');
        }}
        onCancel={() => setConfirmLeave(false)}
      />
    </div>
  );
}

// ============================================================================
// LobbyView — antes de empezar
// ============================================================================
function LobbyView({
  room, approved, pending, meId, isOwner, onApprove, onCopyInvite, onConfigSaved, err, offlineIds,
  spectatorIds, historyRefreshKey,
}: {
  room: RoomResponse;
  approved: MemberDTO[];
  pending: MemberDTO[];
  meId?: string;
  isOwner: boolean;
  onApprove: (uid: string, approve: boolean) => void;
  onCopyInvite: () => void;
  onConfigSaved: (r: RoomResponse) => void;
  err: string | null;
  offlineIds: Set<string>;
  spectatorIds: Set<string>;
  historyRefreshKey: number;
}) {
  // Columna izquierda: jugadores + pendientes + invitación.
  // Columna derecha: configuración (resumen no-admin / editor admin).
  // En pantallas estrechas todo va en una sola columna (CSS grid → flex column).
  const leftCol = (
    <div className="stack" style={{ gap: 14 }}>
      <div className="fade-up" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <div className="eyebrow">Jugadores</div>
        <span className="chip" style={{ padding: '4px 10px' }}>
          <Icon name="users" size={13} color="var(--text-dim)" /> {approved.length}/{room.max_players}
        </span>
      </div>

      <div className="fade-up d1" style={{ display: 'flex', gap: 14, flexWrap: 'wrap', padding: '2px 0' }}>
        {approved.map((m) => (
          <SharedPlayerChip
            key={m.user_id}
            member={m}
            adminId={room.owner_id}
            meId={meId}
            offline={offlineIds.has(m.user_id)}
            waiting={spectatorIds.has(m.user_id)}
          />
        ))}
        {approved.length < room.max_players && (
          <SharedInviteTile onClick={onCopyInvite} />
        )}
      </div>

      {isOwner && (
        <PendingMembersCard members={pending} accent="var(--accent)" onApprove={onApprove} />
      )}

      <div className="fade-up d3">
        <CopyInviteCard url={absoluteUrl(room.invite_link)} label="Copiar enlace de invitación" />
      </div>
    </div>
  );

  const rightCol = (
    <div className="stack" style={{ gap: 14 }}>
      <div className="fade-up d4" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <div className="eyebrow">Configuración</div>
        {isOwner
          ? <span className="tag-admin">Eres admin · puedes editar</span>
          : <span className="chip" style={{ padding: '4px 10px' }}><Icon name="lock" size={12} color="var(--text-faint)" /> Solo el admin edita</span>}
      </div>

      <LobbyConfigEditor room={room} isOwner={isOwner} onSaved={onConfigSaved} />

      <RoundHistoryPanel roomId={room.id} refreshKey={historyRefreshKey} />

      {err && <div className="error fade-up">{err}</div>}
    </div>
  );

  return (
    <div className="wide-grid">
      <div className="wide-side">{leftCol}</div>
      <div className="wide-main">{rightCol}</div>
    </div>
  );
}

// Editor de configuración inline en el lobby. Pre-fill desde la sala. Si hay
// cambios y eres admin, aparece un botón Guardar.
function LobbyConfigEditor({ room, isOwner, onSaved }: {
  room: RoomResponse;
  isOwner: boolean;
  onSaved: (r: RoomResponse) => void;
}) {
  const buildFromRoom = (r: RoomResponse): RoomConfigValue => ({
    name: r.name,
    max_players: r.max_players,
    impostors_count: r.impostors_count,
    discussion_rounds: r.discussion_rounds,
    hint_show_category: r.hint.show_category,
    hint_show_first_letter: r.hint.show_first_letter,
    hint_show_letter_count: r.hint.show_letter_count,
    hint_show_word_hints: r.hint.show_word_hints,
    visibility: r.visibility,
    private_mode: (r.private_mode ?? 'approval') as 'approval' | 'pin',
    pin: '',
    is_betting: r.is_betting,
    bet_amount: r.bet_amount || 10,
    bet_currency: r.bet_currency || 'PEN',
    category_ids: r.category_ids,
  });

  const [v, setV] = useState<RoomConfigValue>(() => buildFromRoom(room));
  const [busy, setBusy] = useState(false);
  const [saveErr, setSaveErr] = useState<string | null>(null);
  const [expanded, setExpanded] = useState(false);

  // Re-hidrata SI la sala cambió en el server (updated_at). Construimos
  // fresh desde `room` actual, no desde un valor memoizado.
  useEffect(() => {
    setV(buildFromRoom(room));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [room.id, room.updated_at]);

  const dirty = useMemo(() => {
    return (
      v.name !== room.name ||
      v.max_players !== room.max_players ||
      v.impostors_count !== room.impostors_count ||
      v.discussion_rounds !== room.discussion_rounds ||
      v.hint_show_category !== room.hint.show_category ||
      v.hint_show_first_letter !== room.hint.show_first_letter ||
      v.hint_show_letter_count !== room.hint.show_letter_count ||
      v.visibility !== room.visibility ||
      (v.visibility === 'private' && v.private_mode !== (room.private_mode ?? 'approval')) ||
      (v.visibility === 'private' && v.private_mode === 'pin' && v.pin !== '') ||
      v.is_betting !== room.is_betting ||
      (v.is_betting && v.bet_amount !== room.bet_amount) ||
      (v.is_betting && v.bet_currency !== room.bet_currency) ||
      v.category_ids.length !== room.category_ids.length ||
      v.category_ids.some((id) => !room.category_ids.includes(id))
    );
  }, [v, room]);

  const save = async () => {
    if (!isOwner || !dirty) return;
    setBusy(true); setSaveErr(null);
    try {
      const patch: any = {
        name: v.name,
        max_players: v.max_players,
        impostors_count: v.impostors_count,
        discussion_rounds: v.discussion_rounds,
        hint_show_category: v.hint_show_category,
        hint_show_first_letter: v.hint_show_first_letter,
        hint_show_letter_count: v.hint_show_letter_count,
        hint_show_word_hints: v.hint_show_word_hints,
        visibility: v.visibility,
        is_betting: v.is_betting,
        category_ids: v.category_ids,
      };
      if (v.visibility === 'private') {
        patch.private_mode = v.private_mode;
        if (v.private_mode === 'pin' && v.pin) patch.pin = v.pin;
      }
      if (v.is_betting) {
        patch.bet_amount = v.bet_amount;
        patch.bet_currency = v.bet_currency;
      }
      const updated = await roomsApi.update(room.id, patch);
      onSaved(updated);
      setV({ ...v, pin: '' });
    } catch (e: any) {
      setSaveErr(e?.message ?? 'No se pudo guardar');
    } finally {
      setBusy(false);
    }
  };

  // Si no eres admin: vista de sólo lectura compacta.
  if (!isOwner) {
    return (
      <div className="fade-up d5">
        <RoomConfigSummary room={room} />
      </div>
    );
  }

  // Admin: header colapsable + editor expandido. Default colapsado.
  return (
    <div className="fade-up d5">
      <button
        type="button"
        onClick={() => setExpanded((x) => !x)}
        className="card"
        style={{
          width: '100%', display: 'flex', alignItems: 'center', gap: 12,
          padding: 14, textAlign: 'left', cursor: 'pointer',
        }}
      >
        <div style={{
          width: 40, height: 40, borderRadius: 11, flex: 'none',
          display: 'grid', placeItems: 'center', background: 'var(--surface-3)',
        }}>
          <Icon name="gear" size={20} color="var(--accent)" />
        </div>
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontWeight: 700, fontSize: '.95em' }}>
            {expanded ? 'Editar configuración' : 'Configuración'}
          </div>
          <div className="dim" style={{ fontSize: '.78em', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            {summaryLine(room)}
          </div>
        </div>
        <div style={{
          width: 28, height: 28, borderRadius: '50%', display: 'grid', placeItems: 'center',
          background: 'var(--surface-2)', color: 'var(--text-dim)',
          transform: expanded ? 'rotate(90deg)' : 'rotate(0deg)',
          transition: 'transform .15s ease',
        }}>
          <Icon name="arrow" size={16} />
        </div>
      </button>

      {expanded && (
        <div style={{ marginTop: 12 }}>
          <RoomConfigEditor value={v} onChange={setV} editable={true} hideName={false} />

          <div style={{ marginTop: 12, display: 'flex', flexDirection: 'column', gap: 8 }}>
            {saveErr && <div className="error">{saveErr}</div>}
            <button
              className="btn"
              onClick={save}
              disabled={!dirty || busy || v.category_ids.length === 0}
              style={{ width: '100%' }}
            >
              {busy ? 'Guardando…' : dirty ? 'Guardar cambios' : 'Sin cambios'}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

function summaryLine(r: RoomResponse): string {
  const bits: string[] = [];
  bits.push(`${r.max_players} jugadores`);
  bits.push(`${r.impostors_count} impostor${r.impostors_count > 1 ? 'es' : ''}`);
  bits.push(`${r.discussion_rounds} ronda${r.discussion_rounds > 1 ? 's' : ''}`);
  if (r.is_betting) bits.push(`apuesta ${r.bet_amount} ${r.bet_currency}`);
  return bits.join(' · ');
}

// ============================================================================
// GameView — durante reveal / discusión / votación / final
// ============================================================================
function GameView({
  room, phase, members, currentTurnId, discussionRound, totalRounds, meId, isOwner,
  role, revealed, setRevealed,
  messages, typing, result, err,
  onSendClue, onTypingChange, onVote, onFinish, onStartNext,
  onRequestVoting, earlyVotingActive, offlineIds,
  voteCounts, myVoteTarget, voteCountdownEndsAt,
  extensionPoll, onVoteExtension,
  spectatorIds,
}: {
  room: RoomResponse;
  phase: Phase;
  members: MemberDTO[];
  currentTurnId: string | null;
  discussionRound: number;
  totalRounds: number;
  meId?: string;
  isOwner: boolean;
  role: RoleInfo | null;
  revealed: boolean;
  setRevealed: (v: boolean) => void;
  messages: ChatMessage[];
  typing: Set<string>;
  result: RoundResult | null;
  err: string | null;
  onSendClue: (text: string) => void;
  onTypingChange: (isTyping: boolean) => void;
  onVote: (target: string) => void;
  onFinish: () => void;
  onStartNext: () => void;
  onRequestVoting: () => void;
  earlyVotingActive: boolean;
  offlineIds: Set<string>;
  /** target_id -> número de votos. Para mostrar "2 votos" debajo de cada candidato. */
  voteCounts: Record<string, number>;
  /** A quién voté yo. Marca con ✓ y deshabilita el "doble click" indeseado. */
  myVoteTarget?: string;
  /** Si != null, hay countdown corriendo. Es timestamp absoluto en ms. */
  voteCountdownEndsAt: number | null;
  /** Estado del extension poll. null cuando no hay poll activo. */
  extensionPoll: null | {
    endsAt: number;
    extendVotes: number;
    voteNowVotes: number;
    totalVoters: number;
    myVote: boolean | null;
    extensionsUsed: number;
    maxExtensions: number;
  };
  onVoteExtension: (extend: boolean) => void;
  /** IDs de miembros marcados como spectator (afuera de la ronda actual). */
  spectatorIds: Set<string>;
}) {
  return (
    <div className="game-view">
      {/* Strip COMPACTO de jugadores */}
      <div className="compact-strip">
        {members.map((m) => {
          const isAdmin = m.user_id === room.owner_id;
          const isMe = m.user_id === meId;
          const isTurn = currentTurnId === m.user_id && phase === 'discussion';
          const isOffline = offlineIds.has(m.user_id);
          const isSpec = spectatorIds.has(m.user_id);
          // Si está offline o es spectator (se quedó fuera de esta ronda),
          // sobrescribimos el "status" del turno para que se vea que no
          // participa.
          const status =
            isOffline ? 'esperando' :
            isSpec    ? 'mirando' :
            phase === 'discussion' && isTurn && typing.has(m.user_id) ? 'escribiendo' :
            phase === 'discussion' && isTurn ? 'pensando' :
            null;
          const dim = isOffline || isSpec;
          return (
            <div key={m.user_id}
              className={'cstrip-item' + (isTurn ? ' active' : '') + (dim ? ' offline' : '')}>
              <div style={{
                position: 'relative',
                opacity: dim ? 0.45 : 1,
                filter: dim ? 'grayscale(0.7)' : 'none',
                transition: 'opacity .2s ease, filter .2s ease',
              }}>
                <Avatar
                  char={m.avatar_char || 'blob'} color={m.avatar_color || '#fff'} bg={m.avatar_bg || '#7c5cff'}
                  size={40} name={m.name}
                  ring={isAdmin || isMe || isTurn}
                />
                {isAdmin && (
                  <div style={{
                    position: 'absolute', top: -4, right: -4,
                    width: 18, height: 18, borderRadius: '50%',
                    background: 'var(--accent)', display: 'grid', placeItems: 'center',
                    boxShadow: '0 0 0 2px var(--bg-1)',
                  }}>
                    <Icon name="crown" size={11} color="#fff" />
                  </div>
                )}
                {isMe && !isAdmin && (
                  <div style={{
                    position: 'absolute', top: -4, right: -6,
                    background: 'var(--ok)', borderRadius: 6,
                    padding: '1px 4px', fontSize: 8, fontWeight: 800, color: '#04221a',
                    boxShadow: '0 0 0 2px var(--bg-1)', letterSpacing: '.05em',
                  }}>TÚ</div>
                )}
                {isOffline && (
                  <div style={{
                    position: 'absolute', bottom: -2, right: -2,
                    width: 12, height: 12, borderRadius: '50%',
                    background: 'var(--bad)',
                    boxShadow: '0 0 0 2px var(--bg-1)',
                  }} />
                )}
              </div>
              <div className="cstrip-name">{isMe ? 'Tú' : m.name}</div>
              {status && <div className={'cstrip-status ' + status}>{status}…</div>}
            </div>
          );
        })}
      </div>

      {/* Reveal: carta gigante centrada */}
      {phase === 'reveal' && role && (
        <div className="fade-up" style={{ marginTop: 14 }}>
          <RoleCard
            role={role.role}
            word={role.word}
            hintFirst={role.hint_first}
            hintLength={role.hint_length}
            showCategory={role.category}
            wordHints={role.word_hints}
            onReady={() => {
              // Cada jugador, al estar listo, pasa a su vista de discusión.
              // El backend ya estableció el turno al iniciar la ronda.
              setRevealed(true);
              // El padre cambiará la fase. Como esto es un componente hijo,
              // pasaremos un callback desde el padre.
            }}
          />
        </div>
      )}

      {/* Discusión: carta arriba (mobile) / izquierda (wide) + chat */}
      {phase === 'discussion' && role && (
        <div className="fade-up wide-grid" style={{ marginTop: 14 }}>
          <div className="wide-side stack" style={{ gap: 12 }}>
            <MiniRoleCard role={role} />
            {isOwner && !earlyVotingActive && (
              <button className="btn ghost" onClick={onRequestVoting}>
                <Icon name="vote" size={18} color="var(--text)" /> Ir a votar ahora
              </button>
            )}
          </div>
          <div className="wide-main">
            <ChatPanel
              messages={messages}
              members={members}
              currentTurnUserId={currentTurnId}
              discussionRound={discussionRound}
              totalRounds={totalRounds}
              meId={meId}
              typing={typing}
              onSend={onSendClue}
              onTypingChange={onTypingChange}
            />
          </div>
        </div>
      )}

      {/* Votación — misma grilla que discusión: panel de votos a un lado,
          chat con historial al otro. El chat queda en modo readOnly para que
          los jugadores releen las pistas antes de decidir. */}
      {/* Extension poll — entre fin de discusión y votación. Pregunta corta:
          ¿queremos otra ronda o vamos a votar ya? Mayoría decide en 10s. */}
      {phase === 'extension' && extensionPoll && (
        <div className="fade-up wide-grid" style={{ marginTop: 14 }}>
          <div className="wide-side stack" style={{ gap: 12 }}>
            <ExtensionPollCard
              poll={extensionPoll}
              onVote={onVoteExtension}
            />
            {role && <MiniRoleCard role={role} />}
          </div>
          <div className="wide-main">
            <ChatPanel
              readOnly
              readOnlyLabel="Pistas dadas en la partida"
              messages={messages}
              members={members}
              currentTurnUserId={currentTurnId}
              discussionRound={discussionRound}
              totalRounds={totalRounds}
              meId={meId}
              typing={typing}
              onSend={onSendClue}
            />
          </div>
        </div>
      )}

      {phase === 'voting' && (
        <div className="fade-up wide-grid" style={{ marginTop: 14 }}>
          <div className="wide-side stack" style={{ gap: 12 }}>
            <div className="card center" style={{ padding: 14 }}>
              <div className="eyebrow">Votación abierta</div>
              <h3 className="h2" style={{ marginTop: 4 }}>¿Quién es el impostor?</h3>
              <VoteCountdownBadge endsAt={voteCountdownEndsAt} />
            </div>
            <div className="vote-grid">
              {members.filter((m) => m.user_id !== meId && !spectatorIds.has(m.user_id)).map((m) => {
                const count = voteCounts[m.user_id] ?? 0;
                const mine  = myVoteTarget === m.user_id;
                return (
                  <button key={m.user_id}
                    onClick={() => onVote(m.user_id)}
                    className={'card vote-card' + (mine ? ' selected' : '')}
                    title={mine ? 'Click para desmarcar' : 'Click para votar por ' + m.name}>
                    <Avatar char={m.avatar_char} color={m.avatar_color} bg={m.avatar_bg} size={40} name={m.name} />
                    <div className="vote-card-body">
                      <div className="vote-name">{m.name}</div>
                      <div className="vote-count">
                        {count === 0 ? <span className="dim">sin votos</span>
                          : <><b>{count}</b> voto{count !== 1 ? 's' : ''}</>}
                      </div>
                    </div>
                    {mine && (
                      <div className="vote-check" aria-label="tu voto">
                        <Icon name="check" size={16} color="#fff" stroke={3} />
                      </div>
                    )}
                  </button>
                );
              })}
            </div>
            {isOwner && (
              <button className="btn ghost" onClick={onFinish}>
                Cerrar votación ahora
              </button>
            )}
          </div>
          <div className="wide-main">
            <ChatPanel
              readOnly
              readOnlyLabel="Pistas dadas en la partida"
              messages={messages}
              members={members}
              currentTurnUserId={currentTurnId}
              discussionRound={discussionRound}
              totalRounds={totalRounds}
              meId={meId}
              typing={typing}
              onSend={onSendClue}
            />
          </div>
        </div>
      )}

      {/* El resultado YA NO se muestra como card aquí. EndGameOverlay (a nivel
          de RoomPage) lo cubre con su pantalla completa de confeti/tristeza.
          Tampoco mostramos botón "Siguiente ronda": tras 5s la sala vuelve
          automáticamente al lobby donde el admin puede iniciar la próxima. */}

      {err && <div className="error fade-up" style={{ marginTop: 14 }}>{err}</div>}

      <style>{`
        .game-view { display:flex; flex-direction:column; }
        .compact-strip {
          display:flex; gap:10px; overflow-x:auto; padding:2px 0 4px;
        }
        .compact-strip::-webkit-scrollbar { display:none; }
        .cstrip-item {
          flex:none; display:flex; flex-direction:column; align-items:center; gap:4px;
          padding:6px; border-radius:14px; min-width:60px;
          transition:background .2s ease;
        }
        .cstrip-item.active {
          background:color-mix(in oklab, var(--accent) 14%, transparent);
        }
        .cstrip-name {
          font-size:.72em; font-weight:700;
          max-width:60px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;
        }
        .cstrip-status {
          font-size:.66em; font-weight:600;
          padding:1px 6px; border-radius:999px;
        }
        .cstrip-status.pensando {
          color: var(--text-faint);
          background: var(--surface-2);
        }
        .cstrip-status.escribiendo {
          color: var(--accent);
          background: color-mix(in oklab, var(--accent) 18%, transparent);
        }
        .cstrip-status.esperando {
          color: var(--bad);
          background: color-mix(in oklab, var(--bad) 16%, transparent);
        }
        .cstrip-status.mirando {
          color: var(--text-faint);
          background: var(--surface-2);
          letter-spacing: .04em;
        }

        /* Grilla de votación — al lado del chat (cuando hay espacio) */
        .vote-grid {
          display:grid; gap:10px;
          grid-template-columns:1fr 1fr;
        }
        .vote-card {
          display:flex; align-items:center; gap:10px;
          padding:12px; cursor:pointer;
          text-align:left; font:inherit; color:var(--text);
          transition:transform .12s ease, background .15s ease, border-color .15s ease;
          position:relative;
        }
        .vote-card:hover {
          transform:translateY(-1px);
          background:color-mix(in oklab, var(--surface-1) 80%, var(--accent) 12%);
          border-color:color-mix(in oklab, var(--accent) 40%, var(--border));
        }
        .vote-card.selected {
          background:color-mix(in oklab, var(--accent) 18%, var(--surface-1));
          border-color:var(--accent);
          box-shadow:0 0 0 1px var(--accent), 0 6px 16px -8px var(--accent);
        }
        .vote-card-body { flex:1; min-width:0; }
        .vote-name { font-weight:700; font-size:.92em; }
        .vote-count {
          font-size:.78em; color:var(--text-dim); margin-top:2px;
        }
        .vote-count b { color:var(--text); font-weight:700; }
        .vote-check {
          flex:none;
          width:24px; height:24px; border-radius:50%;
          background:var(--accent);
          display:grid; place-items:center;
          box-shadow:0 0 0 2px var(--bg-1);
        }
      `}</style>
    </div>
  );
}

// ============================================================================
// MiniRoleCard — versión compacta de la carta durante la discusión
// ============================================================================
function MiniRoleCard({ role }: { role: RoleInfo }) {
  const impostor = role.role === 'impostor';
  return (
    <div className={'mini-card' + (impostor ? ' bad' : '')}>
      <div className="mini-eyebrow">{impostor ? 'TU ROL' : 'TU PALABRA'}</div>
      {impostor ? (
        <div className="mini-impostor">
          <div className="mini-title">IMPOSTOR</div>
          <div className="mini-hints">
            {role.category && <span className="chip on">{role.category}</span>}
            {role.hint_first && <span className="chip">Empieza por <b style={{ color: 'var(--text)' }}>{role.hint_first}</b></span>}
            {role.hint_length && <span className="chip"><b style={{ color: 'var(--text)' }}>{role.hint_length}</b>&nbsp;letras</span>}
          </div>
          {role.word_hints && role.word_hints.length > 0 && (
            <div className="mini-word-hints">
              {role.word_hints.map((h, i) => (
                <span key={i} className="mini-word-hint-chip">{h}</span>
              ))}
            </div>
          )}
        </div>
      ) : (
        <>
          <div className="mini-word">{role.word}</div>
          {role.category && <span className="chip on" style={{ marginTop: 8 }}>{role.category}</span>}
        </>
      )}

      <style>{`
        .mini-card {
          background: linear-gradient(160deg, var(--surface-2), var(--surface-1));
          border: 1px solid var(--border);
          border-radius: var(--radius);
          padding: 14px 16px;
        }
        .mini-card.bad {
          background: linear-gradient(160deg, #1d1117, #140d10);
          border-color: color-mix(in oklab, var(--bad) 40%, transparent);
        }
        .mini-eyebrow {
          font-family: var(--font-display); font-weight: 600; font-size: .68em;
          letter-spacing: .22em; text-transform: uppercase; color: var(--accent);
          margin-bottom: 4px;
        }
        .mini-word {
          font-family: var(--font-display); font-weight: 700;
          font-size: 1.6em; letter-spacing: -.02em;
        }
        .mini-title {
          font-family: var(--font-display); font-weight: 700;
          font-size: 1.3em; color: var(--bad); margin-bottom: 6px;
        }
        .mini-hints { display: flex; gap: 6px; flex-wrap: wrap; }
        .mini-word-hints {
          display: flex; flex-wrap: wrap; gap: 6px;
          margin: 10px 0 0;
        }
        .mini-word-hint-chip {
          font-size: .82em; font-weight: 600; color: var(--text);
          padding: 4px 10px;
          background: color-mix(in oklab, var(--bad) 14%, var(--surface-2));
          border: 1px solid color-mix(in oklab, var(--bad) 30%, var(--border));
          border-radius: 999px;
        }
      `}</style>
    </div>
  );
}

/**
 * Reloj visible de "auto-cierre de votación".
 *
 * Aparece sólo cuando el server confirma que hay un período sin cambios
 * (voting_countdown_started). Calcula los segundos restantes desde el
 * timestamp absoluto en lugar de recibir ticks, lo cual es robusto ante
 * drift de reloj o pestañas pausadas.
 *
 * Si llega otro voto (voting_countdown_cancelled), `endsAt` pasa a null y
 * el componente no renderiza nada.
 */
/**
 * RoundHistoryPanel — Historial de partidas terminadas en la sala.
 *
 * Muestra en orden descendente (la última primero): ronda N, palabra que se
 * jugó, quién(es) fue(ron) impostor(es), si ganó la tripulación o el impostor.
 * Arriba del listado, un resumen rápido: total / impostor wins / crew wins.
 *
 * Se refresca al recibir `round_finished` vía WS (RoomPage hace reload del room
 * y este componente reobtiene su data por su cuenta).
 */
function RoundHistoryPanel({ roomId, refreshKey = 0 }: { roomId: string; refreshKey?: number }) {
  const [data, setData] = useState<RoomHistoryResponse | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    let cancelled = false;
    roomsApi.history(roomId)
      .then((d) => { if (!cancelled) setData(d); })
      .catch(() => {});
    return () => { cancelled = true; };
  }, [roomId, refreshKey]);

  if (!data || data.total_rounds === 0) {
    // Si no hay rondas todavía, no estorbamos con un panel vacío.
    return null;
  }

  return (
    <div className="card fade-up d6" style={{ padding: 0, overflow: 'hidden' }}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="rh-header"
        aria-expanded={open}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 11 }}>
          <div className="rh-icon">
            <Icon name="flag" size={18} color="var(--accent)" />
          </div>
          <div style={{ textAlign: 'left' }}>
            <div style={{ fontWeight: 700, fontSize: '.96em' }}>Historial de partidas</div>
            <div className="dim" style={{ fontSize: '.78em' }}>
              {data.total_rounds} partida{data.total_rounds !== 1 ? 's' : ''}
              {' · '}{data.crew_wins} tripulación · {data.impostor_wins} impostor
            </div>
          </div>
        </div>
        <Icon name="arrow" size={18} color="var(--text-faint)" />
      </button>

      {open && (
        <div className="rh-body">
          {data.rounds.map((r) => (
            <div key={r.round_id} className={'rh-row' + (r.impostors_won ? ' bad' : '')}>
              <div className="rh-number">#{r.round_number}</div>
              <div className="rh-content">
                <div className="rh-word">{r.word}</div>
                <div className="dim rh-meta">{r.category_name}</div>
                <div className="rh-imps">
                  {r.impostors.map((i) => (
                    <span key={i.user_id} className="rh-imp">
                      <Avatar char={i.avatar_char} color={i.avatar_color} bg={i.avatar_bg} size={20} name={i.name} />
                      <span>{i.name}</span>
                    </span>
                  ))}
                  <span className="dim" style={{ fontSize: '.74em' }}>
                    {r.impostors.length === 1 ? 'fue el impostor' : 'fueron impostores'}
                  </span>
                </div>
              </div>
              <div className={'rh-result' + (r.impostors_won ? ' bad' : ' ok')}>
                {r.impostors_won ? 'Impostor' : 'Tripulación'}
              </div>
            </div>
          ))}
        </div>
      )}

      <style>{`
        .rh-header {
          width:100%; display:flex; align-items:center; justify-content:space-between;
          padding:15px 16px; background:transparent; border:0;
          color:var(--text); cursor:pointer; font:inherit;
        }
        .rh-header:hover { background:color-mix(in oklab, var(--surface-2) 50%, transparent); }
        .rh-icon {
          width:32px; height:32px; border-radius:10px;
          background:color-mix(in oklab, var(--accent) 14%, transparent);
          display:grid; place-items:center;
        }
        .rh-body {
          border-top:1px solid var(--border);
          max-height:340px; overflow-y:auto;
        }
        .rh-row {
          display:flex; align-items:center; gap:12px;
          padding:12px 16px;
          border-bottom:1px solid var(--border);
        }
        .rh-row:last-child { border-bottom:0; }
        .rh-number {
          flex:none;
          width:30px; height:30px; border-radius:10px;
          background:var(--surface-2); color:var(--text-dim);
          font-family:var(--font-display); font-weight:700; font-size:.78em;
          display:grid; place-items:center;
        }
        .rh-content { flex:1; min-width:0; }
        .rh-word {
          font-family:var(--font-display); font-weight:700; font-size:.98em;
          overflow:hidden; text-overflow:ellipsis; white-space:nowrap;
        }
        .rh-meta { font-size:.74em; margin-top:1px; }
        .rh-imps {
          display:flex; flex-wrap:wrap; gap:8px; align-items:center;
          margin-top:4px;
        }
        .rh-imp {
          display:inline-flex; align-items:center; gap:5px;
          font-size:.78em; font-weight:600;
          padding:2px 7px 2px 2px; border-radius:999px;
          background:color-mix(in oklab, var(--bad) 14%, var(--surface-2));
          border:1px solid color-mix(in oklab, var(--bad) 30%, var(--border));
        }
        .rh-result {
          flex:none;
          padding:5px 10px; border-radius:999px;
          font-size:.72em; font-weight:700; letter-spacing:.04em;
        }
        .rh-result.ok {
          color:var(--ok);
          background:color-mix(in oklab, var(--ok) 12%, transparent);
          border:1px solid color-mix(in oklab, var(--ok) 30%, var(--border));
        }
        .rh-result.bad {
          color:var(--bad);
          background:color-mix(in oklab, var(--bad) 12%, transparent);
          border:1px solid color-mix(in oklab, var(--bad) 30%, var(--border));
        }
      `}</style>
    </div>
  );
}

/**
 * ExtensionPollCard — UI del poll de extensión: dos botones grandes ("otra
 * ronda" vs "votar ya") con conteos en vivo y countdown.
 *
 * El usuario puede cambiar su voto antes de que expire (sólo broadcastea el
 * último al hacer click). El server resuelve al expirar el timer o cuando
 * todos los votantes elegibles ya votaron.
 */
function ExtensionPollCard({
  poll, onVote,
}: {
  poll: {
    endsAt: number;
    extendVotes: number;
    voteNowVotes: number;
    totalVoters: number;
    myVote: boolean | null;
    extensionsUsed: number;
    maxExtensions: number;
  };
  onVote: (extend: boolean) => void;
}) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 200);
    return () => window.clearInterval(id);
  }, []);
  const remainingMs = Math.max(0, poll.endsAt - now);
  const sec = Math.ceil(remainingMs / 1000);

  return (
    <div className="card ext-card" style={{ padding: 16 }}>
      <div className="ext-head">
        <div className="eyebrow">¿Otra ronda?</div>
        <span className="ext-timer">{sec}s</span>
      </div>
      <h3 className="h2" style={{ marginTop: 4 }}>¿Quieres más discusión o ir a votar?</h3>
      <p className="dim" style={{ marginTop: 6, fontSize: '.86em' }}>
        Si la mayoría pide otra ronda, ganan una pasada extra de pistas. Si no, empieza la votación.
        {' '}
        <span style={{ color: 'var(--text-faint)' }}>
          (extensión {poll.extensionsUsed + 1} de {poll.maxExtensions})
        </span>
      </p>

      <div className="ext-options">
        <button
          type="button"
          onClick={() => onVote(true)}
          className={'ext-btn' + (poll.myVote === true ? ' selected' : '')}
        >
          <div className="ext-btn-label">Otra ronda</div>
          <div className="ext-btn-count">
            <b>{poll.extendVotes}</b>
            <span className="dim">/{poll.totalVoters}</span>
          </div>
          {poll.myVote === true && (
            <div className="ext-check">
              <Icon name="check" size={14} color="#fff" stroke={3} />
            </div>
          )}
        </button>

        <button
          type="button"
          onClick={() => onVote(false)}
          className={'ext-btn' + (poll.myVote === false ? ' selected danger' : ' danger')}
        >
          <div className="ext-btn-label">Votar ya</div>
          <div className="ext-btn-count">
            <b>{poll.voteNowVotes}</b>
            <span className="dim">/{poll.totalVoters}</span>
          </div>
          {poll.myVote === false && (
            <div className="ext-check bad">
              <Icon name="check" size={14} color="#fff" stroke={3} />
            </div>
          )}
        </button>
      </div>

      <style>{`
        .ext-head { display:flex; align-items:center; justify-content:space-between; }
        .ext-timer {
          font-family:var(--font-display); font-weight:700;
          font-size:1.1em;
          padding:3px 10px; border-radius:999px;
          background:color-mix(in oklab, var(--bad) 14%, var(--surface-2));
          color:var(--bad);
          border:1px solid color-mix(in oklab, var(--bad) 35%, var(--border));
        }
        .ext-options {
          display:grid; grid-template-columns:1fr 1fr; gap:10px;
          margin-top:14px;
        }
        .ext-btn {
          position:relative;
          display:flex; flex-direction:column; align-items:center; justify-content:center;
          gap:6px;
          padding:18px 14px;
          background:var(--surface-1);
          border:1.5px solid var(--border);
          border-radius:14px;
          color:var(--text); font:inherit; cursor:pointer;
          transition:transform .12s ease, background .15s ease, border-color .15s ease;
        }
        .ext-btn:hover {
          transform:translateY(-1px);
          background:color-mix(in oklab, var(--surface-1) 80%, var(--accent) 10%);
          border-color:color-mix(in oklab, var(--accent) 40%, var(--border));
        }
        .ext-btn.danger:hover {
          background:color-mix(in oklab, var(--surface-1) 80%, var(--bad) 10%);
          border-color:color-mix(in oklab, var(--bad) 40%, var(--border));
        }
        .ext-btn.selected {
          background:color-mix(in oklab, var(--accent) 20%, var(--surface-1));
          border-color:var(--accent);
          box-shadow:0 0 0 1px var(--accent), 0 6px 16px -8px var(--accent);
        }
        .ext-btn.selected.danger {
          background:color-mix(in oklab, var(--bad) 20%, var(--surface-1));
          border-color:var(--bad);
          box-shadow:0 0 0 1px var(--bad), 0 6px 16px -8px var(--bad);
        }
        .ext-btn-label {
          font-family:var(--font-display); font-weight:700; font-size:1.05em;
        }
        .ext-btn-count {
          font-size:.85em; color:var(--text-dim);
        }
        .ext-btn-count b { color:var(--text); font-size:1.15em; }
        .ext-check {
          position:absolute; top:8px; right:8px;
          width:22px; height:22px; border-radius:50%;
          background:var(--accent);
          display:grid; place-items:center;
          box-shadow:0 0 0 2px var(--bg-1);
        }
        .ext-check.bad { background:var(--bad); }
      `}</style>
    </div>
  );
}

function VoteCountdownBadge({ endsAt }: { endsAt: number | null }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (endsAt == null) return;
    const id = window.setInterval(() => setNow(Date.now()), 100);
    return () => window.clearInterval(id);
  }, [endsAt]);

  if (endsAt == null) return null;
  const remaining = Math.max(0, endsAt - now);
  const sec = Math.ceil(remaining / 1000);
  // Ring SVG simple: el stroke-dasharray refleja el porcentaje restante.
  // Asumimos duración nominal de 10s (el server lo envía pero acá usamos
  // un cap visual de 10s; si el countdown fuera más largo, igual baja).
  const TOTAL = 10000;
  const pct = Math.max(0, Math.min(1, remaining / TOTAL));
  const r = 18; const c = 2 * Math.PI * r;
  return (
    <div className="vc-wrap" style={{ marginTop: 10 }}>
      <svg width="48" height="48" viewBox="0 0 48 48">
        <circle cx="24" cy="24" r={r} fill="none" stroke="var(--border)" strokeWidth="3" />
        <circle cx="24" cy="24" r={r} fill="none"
          stroke="var(--bad)" strokeWidth="3"
          strokeDasharray={`${c * pct} ${c}`}
          strokeLinecap="round"
          transform="rotate(-90 24 24)"
          style={{ transition: 'stroke-dasharray .15s linear' }} />
        <text x="24" y="28" textAnchor="middle"
          fontFamily="var(--font-display)" fontWeight="700" fontSize="14"
          fill="var(--text)">{sec}</text>
      </svg>
      <div className="vc-label dim">Sin más cambios — cerrando en <b>{sec}s</b></div>
      <style>{`
        .vc-wrap {
          display:flex; align-items:center; gap:10px;
          justify-content:center;
        }
        .vc-label { font-size:.85em; }
        .vc-label b { color:var(--bad); }
      `}</style>
    </div>
  );
}

function CopyCode({ code }: { code: string }) {
  const [done, setDone] = useState(false);
  const copy = () => {
    navigator.clipboard?.writeText(code).catch(() => {});
    setDone(true);
    window.setTimeout(() => setDone(false), 1400);
  };
  return (
    <button onClick={copy} className="chip" style={{
      cursor: 'pointer', letterSpacing: '.12em', fontWeight: 700,
      background: 'color-mix(in oklab, var(--accent) 14%, transparent)',
      borderColor: 'color-mix(in oklab, var(--accent) 40%, transparent)', color: 'var(--text)',
    }}>
      {done ? <><Icon name="check" size={13} color="var(--ok)" stroke={3} /> Copiado</> : <>{code} <Icon name="copy" size={13} color="var(--text-dim)" /></>}
    </button>
  );
}
