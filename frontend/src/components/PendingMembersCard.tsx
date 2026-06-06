import { Avatar } from '@/components/Avatar';

/**
 * PendingMembersCard — tarjeta admin con la lista de solicitudes pendientes
 * de aprobar. Cualquier juego con modo "approval" la puede usar; sólo le
 * pasamos su accent y un callback de aprobar/rechazar.
 *
 * Cada miembro debe tener al menos {user_id, name, avatar_*}. Mantengo el
 * tipo abierto para que funcione con TuttiMember y RoomMember sin requerir
 * un cast.
 */
interface MemberLike {
  user_id: string;
  name: string;
  avatar_char: string;
  avatar_color: string;
  avatar_bg: string;
}

interface Props {
  members: MemberLike[];
  accent: string;
  onApprove: (userId: string, approve: boolean) => void;
}

export function PendingMembersCard({ members, accent, onApprove }: Props) {
  if (members.length === 0) return null;
  return (
    <div className="card fade-up" style={{
      padding: 12,
      borderColor: `color-mix(in oklab, ${accent} 45%, var(--border))`,
      background: `color-mix(in oklab, ${accent} 8%, var(--surface-1))`,
    }}>
      <div className="eyebrow" style={{ color: accent, marginBottom: 8 }}>
        Solicitudes ({members.length})
      </div>
      <div className="stack" style={{ gap: 8 }}>
        {members.map((m) => (
          <div key={m.user_id} style={{
            display: 'flex', alignItems: 'center', gap: 10,
            background: 'var(--surface-2)', borderRadius: 10, padding: '8px 10px',
          }}>
            <Avatar char={m.avatar_char} color={m.avatar_color} bg={m.avatar_bg}
              size={34} name={m.name} />
            <div style={{ flex: 1, fontWeight: 700 }}>{m.name}</div>
            <button type="button" className="btn ghost"
              onClick={() => onApprove(m.user_id, false)}
              style={{ width: 'auto', padding: '6px 10px', flex: 'none', fontSize: '.82em' }}>
              Rechazar
            </button>
            <button type="button" className="btn"
              onClick={() => onApprove(m.user_id, true)}
              style={{
                width: 'auto', padding: '6px 14px', flex: 'none', fontSize: '.85em',
                background: accent, color: '#1a1100',
              }}>
              Aceptar
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}
