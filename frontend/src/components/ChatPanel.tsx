import { useEffect, useRef, useState } from 'react';
import { Avatar, Icon } from './Avatar';
import type { ChatMessage, MemberDTO } from '@/api/types';

interface Props {
  /** Mensajes acumulados (DESC en server, mostramos ASC). */
  messages: ChatMessage[];
  /** Lista de miembros aprobados — para mostrar info de quién tipea / turno. */
  members: MemberDTO[];
  /** ID del jugador a quien le toca hablar. null si no hay turno activo. */
  currentTurnUserId: string | null;
  /** Round de discusión actual (1..N) y total (N). */
  discussionRound: number;
  totalRounds: number;
  /** Mi ID — para saber si es mi turno y diferenciar mensajes. */
  meId?: string;
  /** Usuarios que están "escribiendo" ahora mismo. */
  typing: Set<string>;
  /** Callback cuando enviamos un clue. */
  onSend: (content: string) => Promise<void> | void;
  /** Callback al cambiar el estado de typing (debounced). */
  onTypingChange?: (isTyping: boolean) => void;
  /** Si true, oculta el input — modo "histórico" para fase de votación. */
  readOnly?: boolean;
  /** Texto del header en modo readOnly. */
  readOnlyLabel?: string;
}

export function ChatPanel({
  messages, members, currentTurnUserId, discussionRound, totalRounds, meId, typing, onSend, onTypingChange,
  readOnly = false, readOnlyLabel,
}: Props) {
  const [text, setText] = useState('');
  const [sending, setSending] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const typingTimer = useRef<number | null>(null);
  const isMyTurn = !!meId && currentTurnUserId === meId;

  // autoscroll al final cuando llega mensaje
  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages.length]);

  // signal typing on/off al servidor con debounce
  useEffect(() => {
    if (!onTypingChange) return;
    if (!isMyTurn) return;
    if (text.length === 0) {
      onTypingChange(false);
      return;
    }
    onTypingChange(true);
    if (typingTimer.current) window.clearTimeout(typingTimer.current);
    typingTimer.current = window.setTimeout(() => onTypingChange(false), 2500);
    return () => { if (typingTimer.current) window.clearTimeout(typingTimer.current); };
  }, [text, isMyTurn, onTypingChange]);

  const send = async () => {
    const v = text.trim();
    if (!v || sending) return;
    setSending(true);
    try {
      await onSend(v);
      setText('');
      onTypingChange?.(false);
    } finally { setSending(false); }
  };

  const onKey = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') { e.preventDefault(); void send(); }
  };

  const turnPlayer = members.find((m) => m.user_id === currentTurnUserId);
  const typingNames = Array.from(typing).map((id) => members.find((m) => m.user_id === id)?.name).filter(Boolean) as string[];

  return (
    <div className={'chat-panel' + (readOnly ? ' chat-readonly' : '')}>
      {/* Cabecera con turno y ronda (o sello de "histórico" en readOnly) */}
      <div className="chat-header">
        <div>
          <div className="eyebrow">
            {readOnly ? (readOnlyLabel ?? 'Historial de pistas') : `Discusión · ronda ${discussionRound} de ${totalRounds}`}
          </div>
          {!readOnly && (
            <div className="chat-turn">
              {turnPlayer ? (
                <>
                  <Avatar
                    char={turnPlayer.avatar_char || 'blob'}
                    color={turnPlayer.avatar_color || '#ffffff'}
                    bg={turnPlayer.avatar_bg || '#7c5cff'}
                    size={28} name={turnPlayer.name}
                  />
                  <b>{turnPlayer.user_id === meId ? 'Es tu turno' : `Turno de ${turnPlayer.name}`}</b>
                </>
              ) : (
                <span className="dim">Esperando…</span>
              )}
            </div>
          )}
          {readOnly && (
            <div className="dim" style={{ marginTop: 6, fontSize: '.85em' }}>
              Repasa lo que dijo cada jugador antes de votar
            </div>
          )}
        </div>
      </div>

      {/* Lista de mensajes */}
      <div className="chat-scroll" ref={scrollRef}>
        {messages.length === 0 && (
          <div className="chat-empty">
            <div className="chat-empty-icon">
              <Icon name="chat" size={28} color="var(--accent)" />
            </div>
            <div className="chat-empty-title">Aún no hay pistas</div>
            <div className="chat-empty-sub">
              {isMyTurn ? 'Empieza tú — escribe abajo.' : 'Esperando la primera pista…'}
            </div>
          </div>
        )}
        {messages.map((m, i) => {
          const prev = messages[i - 1];
          const newRound = !prev || prev.discussion_round !== m.discussion_round;
          const grouped = prev && prev.user_id === m.user_id && prev.discussion_round === m.discussion_round;
          const mine = m.user_id === meId;
          return (
            <div key={m.id}>
              {newRound && (
                <div className="chat-round-sep">
                  <span>Ronda {m.discussion_round} de {totalRounds}</span>
                </div>
              )}
              <div className={'chat-row' + (mine ? ' mine' : '')}>
                {!grouped && !mine && (
                  <Avatar
                    char={m.avatar_char || 'blob'}
                    color={m.avatar_color || '#ffffff'}
                    bg={m.avatar_bg || '#7c5cff'}
                    size={28} name={m.name}
                  />
                )}
                {grouped && !mine && <div style={{ width: 28 }} />}
                <div className="chat-bubble">
                  {!grouped && (
                    <div className="chat-meta">
                      <span className="chat-name">{mine ? 'Tú' : m.name}</span>
                    </div>
                  )}
                  <div className="chat-content">{m.content}</div>
                </div>
              </div>
            </div>
          );
        })}
        {typingNames.length > 0 && (
          <div className="chat-typing">
            <span className="tdot" /><span className="tdot" /><span className="tdot" />
            <span style={{ marginLeft: 8 }}>
              {typingNames.length === 1
                ? `${typingNames[0]} está escribiendo…`
                : `${typingNames.length} personas escribiendo…`}
            </span>
          </div>
        )}
      </div>

      {/* Input — sólo en modo activo. En readOnly el chat queda como historial. */}
      {!readOnly && (
        <div className={'chat-input' + (isMyTurn ? ' my-turn' : '')}>
          <input
            className="input"
            type="text"
            placeholder={isMyTurn ? 'Escribe tu pista…' : 'Espera tu turno'}
            disabled={!isMyTurn || sending}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={onKey}
            maxLength={160}
            autoFocus={isMyTurn}
          />
          <button
            className="btn"
            style={{ width: 'auto', padding: '0 16px' }}
            disabled={!isMyTurn || !text.trim() || sending}
            onClick={send}
          >
            <Icon name="send" size={18} color="#fff" />
          </button>
        </div>
      )}

      <style>{`
        .chat-panel {
          display: flex; flex-direction: column;
          background: var(--surface-1);
          border: 1px solid var(--border);
          border-radius: var(--radius);
          overflow: hidden;
        }
        .chat-header {
          padding: 12px 14px;
          border-bottom: 1px solid var(--border);
          background: var(--bg-1);
        }
        .chat-turn {
          display: flex; align-items: center; gap: 8px;
          margin-top: 6px; font-size: .92em;
        }
        .chat-scroll {
          padding: 12px;
          height: 280px;
          overflow-y: auto;
          display: flex; flex-direction: column; gap: 8px;
        }
        @media (min-width: 900px) {
          .chat-scroll { height: 520px; }
        }
        .chat-scroll::-webkit-scrollbar { width: 4px; }
        .chat-scroll::-webkit-scrollbar-thumb { background: var(--border-strong); border-radius: 2px; }
        .chat-empty {
          text-align: center; padding: 32px 0;
          display: flex; flex-direction: column; align-items: center; gap: 10px;
        }
        .chat-empty-icon {
          width: 56px; height: 56px; border-radius: 18px;
          display: grid; place-items: center;
          background: color-mix(in oklab, var(--accent) 14%, transparent);
        }
        .chat-empty-title {
          font-family: var(--font-display); font-weight: 700; font-size: 1em;
          color: var(--text);
        }
        .chat-empty-sub { color: var(--text-dim); font-size: .85em; }

        .chat-round-sep {
          display: flex; align-items: center; gap: 10px;
          margin: 14px 4px 6px; color: var(--text-faint);
          font-size: .68em; font-weight: 700;
          letter-spacing: .18em; text-transform: uppercase;
        }
        .chat-round-sep::before,
        .chat-round-sep::after {
          content: ''; flex: 1; height: 1px; background: var(--border);
        }
        .chat-row {
          display: flex; gap: 8px; align-items: flex-start;
        }
        .chat-row.mine { justify-content: flex-end; }
        .chat-bubble {
          background: var(--surface-2);
          border: 1px solid var(--border);
          border-radius: 14px;
          padding: 8px 12px;
          max-width: 78%;
          font-size: .92em;
        }
        .chat-row.mine .chat-bubble {
          background: color-mix(in oklab, var(--accent) 22%, var(--surface-2));
          border-color: color-mix(in oklab, var(--accent) 40%, var(--border));
        }
        .chat-meta {
          display: flex; align-items: center; gap: 8px;
          font-size: .74em; margin-bottom: 3px;
        }
        .chat-name { font-weight: 700; color: var(--text); }
        .chat-round {
          color: var(--text-faint); font-weight: 600;
          background: var(--surface-3); border-radius: 999px;
          padding: 1px 6px; font-size: .9em;
        }
        .chat-content {
          color: var(--text); line-height: 1.4;
          word-wrap: break-word; white-space: pre-wrap;
        }
        .chat-typing {
          display: flex; align-items: center; gap: 4px;
          color: var(--text-dim); font-size: .82em; margin-top: 4px;
        }
        .chat-input {
          display: flex; gap: 8px;
          padding: 10px;
          border-top: 1px solid var(--border);
          background: var(--bg-1);
          transition: background .2s ease, border-color .2s ease;
        }
        .chat-input.my-turn {
          background: color-mix(in oklab, var(--accent) 6%, var(--bg-1));
          border-top: 1px solid color-mix(in oklab, var(--accent) 35%, var(--border));
        }
        .chat-input .input {
          padding: 10px 12px;
          transition: border-color .15s ease;
        }
        .chat-input.my-turn .input {
          border-color: color-mix(in oklab, var(--accent) 55%, var(--border));
        }
      `}</style>
    </div>
  );
}
