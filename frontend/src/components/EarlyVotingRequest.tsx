import { Avatar, Icon } from './Avatar';
import type { MemberDTO } from '@/api/types';

interface Props {
  /** Quién pidió la votación adelantada. */
  requestedBy?: MemberDTO;
  /** Mi propio user_id, para saber si ya respondí. */
  meId?: string;
  accepts: number;
  rejects: number;
  total: number;
  threshold: number;
  /** Si ya respondí. */
  myAnswer?: boolean | null;
  /** Si tengo permitido responder (todos pueden, incluso el admin). */
  canAnswer: boolean;
  busy?: boolean;
  onAnswer: (accept: boolean) => void;
}

/**
 * Modal full-screen sobre el .device. Pide al jugador aceptar o rechazar la
 * solicitud de votación adelantada. Muestra el contador en vivo.
 */
export function EarlyVotingRequest({
  requestedBy, meId, accepts, rejects, total, threshold,
  myAnswer, canAnswer, busy, onAnswer,
}: Props) {
  const remaining = total - accepts - rejects;
  return (
    <div className="evr-overlay">
      <div className="evr-bg" />
      <div className="evr-modal fade-up">
        <div className="evr-header">
          <div className="evr-eyebrow">Solicitud del anfitrión</div>
          <h2 className="h2" style={{ marginTop: 6 }}>¿Vamos a votar ya?</h2>
          {requestedBy && (
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginTop: 14 }}>
              <Avatar
                char={requestedBy.avatar_char || 'blob'}
                color={requestedBy.avatar_color || '#fff'}
                bg={requestedBy.avatar_bg || '#7c5cff'}
                size={42}
                name={requestedBy.name}
              />
              <div className="dim" style={{ fontSize: '.9em', lineHeight: 1.4 }}>
                <b style={{ color: 'var(--text)' }}>{requestedBy.user_id === meId ? 'Tú' : requestedBy.name}</b>
                {' '}quiere saltar a la votación antes de completar las rondas de discusión.
              </div>
            </div>
          )}
        </div>

        <div className="evr-tally">
          <div className="evr-tally-item">
            <div className="evr-num evr-accent">{accepts}</div>
            <div className="evr-label">Aceptar</div>
          </div>
          <div className="evr-tally-item">
            <div className="evr-num">{rejects}</div>
            <div className="evr-label">Rechazar</div>
          </div>
          <div className="evr-tally-item">
            <div className="evr-num">{remaining}</div>
            <div className="evr-label">Pendientes</div>
          </div>
        </div>

        <div className="evr-progress">
          <div className="evr-bar" style={{ width: `${(accepts / Math.max(1, threshold)) * 100}%` }} />
          <div className="evr-progress-label">
            Faltan <b style={{ color: 'var(--text)' }}>{Math.max(0, threshold - accepts)}</b> aceptar
            para superar la mitad ({threshold}/{total})
          </div>
        </div>

        {canAnswer ? (
          myAnswer == null ? (
            <div className="evr-actions">
              <button className="btn ghost" disabled={busy} onClick={() => onAnswer(false)}>
                Seguir discutiendo
              </button>
              <button className="btn" disabled={busy} onClick={() => onAnswer(true)}>
                Aceptar votar ya <Icon name="vote" size={18} color="#fff" />
              </button>
            </div>
          ) : (
            <div className="evr-done">
              <Icon name="check" size={20} color={myAnswer ? 'var(--ok)' : 'var(--text-faint)'} stroke={3} />
              {myAnswer ? 'Aceptaste votar ya' : 'Elegiste seguir discutiendo'}
              <span className="dim" style={{ marginLeft: 6 }}>· esperando a los demás</span>
            </div>
          )
        ) : (
          <div className="evr-done dim">Esperando respuesta de los jugadores…</div>
        )}
      </div>

      <style>{`
        .evr-overlay {
          position: absolute; inset: 0;
          display: grid; place-items: center;
          z-index: 70;
        }
        .evr-bg {
          position: absolute; inset: 0;
          background: rgba(8, 8, 11, 0.78);
          backdrop-filter: blur(8px);
          animation: evrFade 0.3s ease-out both;
        }
        .evr-modal {
          position: relative;
          width: calc(100% - 32px);
          max-width: 380px;
          background: linear-gradient(160deg, var(--surface-2), var(--surface-1));
          border: 1px solid var(--border-strong);
          border-radius: var(--radius-lg);
          padding: 22px;
          box-shadow: var(--shadow);
        }
        .evr-eyebrow {
          font-family: var(--font-display); font-weight: 600; font-size: .68em;
          letter-spacing: .22em; text-transform: uppercase; color: var(--accent);
        }
        .evr-header { margin-bottom: 18px; }
        .evr-tally {
          display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 8px;
          background: var(--surface-2); border-radius: var(--radius);
          padding: 14px; margin-bottom: 14px;
          border: 1px solid var(--border);
        }
        .evr-tally-item { text-align: center; }
        .evr-num {
          font-family: var(--font-display); font-weight: 700; font-size: 2em;
          color: var(--text); line-height: 1;
        }
        .evr-num.evr-accent { color: var(--accent); }
        .evr-label {
          font-size: .72em; color: var(--text-dim); font-weight: 600;
          letter-spacing: .06em; text-transform: uppercase; margin-top: 4px;
        }
        .evr-progress {
          position: relative; height: 8px;
          background: var(--surface-3); border-radius: 999px;
          margin-bottom: 6px; overflow: hidden;
        }
        .evr-bar {
          height: 100%; background: var(--accent);
          border-radius: 999px; transition: width .3s ease;
        }
        .evr-progress-label {
          color: var(--text-dim); font-size: .78em; text-align: center;
          margin: 8px 0 18px;
        }
        .evr-actions {
          display: flex; gap: 10px;
        }
        .evr-done {
          display: flex; align-items: center; justify-content: center; gap: 8px;
          padding: 14px; background: var(--surface-2);
          border: 1px solid var(--border); border-radius: var(--radius);
          font-size: .88em; color: var(--text);
        }
        @keyframes evrFade { from { opacity: 0; } to { opacity: 1; } }
      `}</style>
    </div>
  );
}
