import { Avatar, Icon } from './Avatar';

/**
 * PlayerChip — avatar de un jugador con corona si es admin, badge "TÚ" si soy
 * yo, y opcionalmente badge "OFFLINE" / "ESPERA" si está desconectado /
 * spectator. Reutilizable entre juegos: cada uno pasa su `accent` color para
 * que la corona del admin combine con la marca del juego.
 *
 * Conscientemente liviano: NO accede a state global ni hooks externos. Se
 * monta dentro de cualquier layout (strip horizontal, grid, sidebar, etc).
 */
export interface PlayerChipMember {
  user_id: string;
  name: string;
  avatar_char: string;
  avatar_bg: string;
  avatar_color: string;
}

interface Props {
  member: PlayerChipMember;
  /** ID del admin de la sala. Si coincide → corona. */
  adminId?: string;
  /** Mi user id — para mostrar el badge "TÚ" en mi propio chip. */
  meId?: string;
  /** Hex del accent del juego (corona, "TÚ" badge bg). */
  accent?: string;
  /** Estado del jugador para el badge inferior. */
  offline?: boolean;
  waiting?: boolean; // spectator esperando próxima ronda
  /** Tamaño del avatar. */
  size?: number;
  /** Texto opcional debajo del nombre (ej. "admin", "3 pts"). */
  subtitle?: string;
}

export function PlayerChip({
  member, adminId, meId, accent = 'var(--accent)',
  offline = false, waiting = false, size = 60, subtitle,
}: Props) {
  const isAdmin = member.user_id === adminId;
  const isMe    = member.user_id === meId;
  const dim     = offline || waiting;
  const tileW   = Math.max(size + 12, 72);

  return (
    <div className="pc-root" style={{ width: tileW }}>
      <div className="pc-wrap" style={{
        opacity: dim ? 0.45 : 1,
        filter:  dim ? 'grayscale(0.7)' : 'none',
      }}>
        <Avatar
          char={member.avatar_char || 'blob'}
          color={member.avatar_color || '#fff'}
          bg={member.avatar_bg || '#7c5cff'}
          size={size}
          name={member.name}
          ring={isAdmin || isMe}
        />
        {isAdmin && (
          <div className="pc-crown" style={{
            background: accent,
            color: '#fff',
          }}>
            <Icon name="crown" size={Math.round(size * 0.22)} color="#fff" />
          </div>
        )}
        {isMe && !isAdmin && (
          <div className="pc-me" style={{
            background: 'var(--ok)',
            color: '#04221a',
          }}>TÚ</div>
        )}
        {(offline || waiting) && (
          <div className={'pc-status ' + (offline ? 'pc-bad' : 'pc-faint')}>
            {offline ? 'OFFLINE' : 'ESPERA'}
          </div>
        )}
      </div>
      <div className="pc-name">{isMe ? 'Tú' : (member.name || '...')}</div>
      {subtitle && <div className="pc-sub dim">{subtitle}</div>}
      {isAdmin && !subtitle && <div className="pc-sub dim">admin</div>}

      <style>{`
        .pc-root { flex: none; text-align: center; }
        .pc-wrap {
          position: relative;
          display: inline-block;
          transition: opacity .2s ease, filter .2s ease;
        }
        .pc-crown {
          position: absolute; top: -4px; right: -2px;
          width: 22px; height: 22px; border-radius: 50%;
          display: grid; place-items: center;
          box-shadow: 0 0 0 2.5px var(--bg-1);
        }
        .pc-me {
          position: absolute; top: -4px; right: -6px;
          background: var(--ok); border-radius: 6px;
          padding: 1px 5px; font-size: 9px; font-weight: 800;
          box-shadow: 0 0 0 2.5px var(--bg-1);
          letter-spacing: .05em;
        }
        .pc-status {
          position: absolute; bottom: -2px; left: 50%;
          transform: translateX(-50%);
          padding: 1px 7px; border-radius: 999px;
          font-size: 9px; font-weight: 700; letter-spacing: .04em;
          white-space: nowrap;
        }
        .pc-status.pc-bad {
          color: var(--bad);
          background: color-mix(in oklab, var(--bad) 25%, var(--bg-1));
          border: 1px solid color-mix(in oklab, var(--bad) 50%, var(--border));
        }
        .pc-status.pc-faint {
          color: var(--text-dim);
          background: color-mix(in oklab, var(--text-faint) 30%, var(--bg-1));
          border: 1px solid var(--border);
        }
        .pc-name {
          font-size: .78em; font-weight: 700; margin-top: 7px;
          overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
        }
        .pc-sub { font-size: .7em; margin-top: 1px; }
      `}</style>
    </div>
  );
}
