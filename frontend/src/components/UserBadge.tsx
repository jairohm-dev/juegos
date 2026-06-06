import { Link } from 'react-router-dom';
import { Avatar } from './Avatar';
import { useAuthStore } from '@/state/auth';

interface Props {
  /** Tamaño del avatar en píxeles. */
  size?: number;
  /** Muestra el nombre al lado (oculto en pantallas estrechas si false). */
  showName?: boolean;
  /** Hace que el badge sea un link a /profile. */
  linkable?: boolean;
}

/**
 * Chip pequeño con avatar + nombre del usuario actual. Sirve para tener
 * presencia de identidad en todas las pantallas autenticadas.
 */
export function UserBadge({ size = 30, showName = true, linkable = true }: Props) {
  const user = useAuthStore((s) => s.user);
  if (!user) return null;

  const inner = (
    <>
      <Avatar
        char={user.avatar_char || 'blob'}
        bg={user.avatar_bg || '#7c5cff'}
        color={user.avatar_color || '#ffffff'}
        size={size}
        name={user.name}
      />
      {showName && (
        <div style={{ minWidth: 0, lineHeight: 1.15 }}>
          <div style={{
            fontFamily: 'var(--font-display)', fontWeight: 700, fontSize: '.86em',
            overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', maxWidth: 120,
          }}>{user.name}</div>
          <div className="dim" style={{ fontSize: '.7em', fontWeight: 600 }}>
            {user.balance.toFixed(2)} {user.currency_code}
          </div>
        </div>
      )}
    </>
  );

  const style: React.CSSProperties = {
    display: 'flex', alignItems: 'center', gap: 8,
    padding: '4px 10px 4px 4px', borderRadius: 999,
    background: 'var(--surface-2)', border: '1px solid var(--border)',
    textDecoration: 'none', color: 'var(--text)',
  };

  return linkable
    ? <Link to="/profile" style={style}>{inner}</Link>
    : <div style={style}>{inner}</div>;
}
