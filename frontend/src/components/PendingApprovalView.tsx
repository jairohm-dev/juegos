import { Icon } from '@/components/Avatar';

/**
 * PendingApprovalView — pantalla compartida que ve un usuario cuando entró a
 * una sala privada en modo "approval" y aún no fue aceptado por el admin.
 * Cualquier juego puede mostrarla pasando el `accent` y el nombre de la sala.
 */
interface Props {
  roomName: string;
  accent: string;
}

export function PendingApprovalView({ roomName, accent }: Props) {
  return (
    <div className="stack center" style={{ gap: 18, padding: '32px 12px', maxWidth: 420, margin: '0 auto' }}>
      <div style={{
        width: 88, height: 88, borderRadius: '50%',
        background: `color-mix(in oklab, ${accent} 16%, var(--surface-1))`,
        border: `2px solid color-mix(in oklab, ${accent} 45%, var(--border))`,
        display: 'grid', placeItems: 'center',
        animation: 'pendingPulse 1.8s ease-in-out infinite',
        // @ts-expect-error CSS var
        '--pa-accent': accent,
      }}>
        <Icon name="lock" size={36} color={accent} />
      </div>
      <div className="h2" style={{ textAlign: 'center', margin: 0 }}>
        Esperando aprobación
      </div>
      <div className="dim" style={{ textAlign: 'center', maxWidth: 320 }}>
        El admin de <b>{roomName}</b> debe aceptar tu solicitud para que puedas entrar.
        Verás la sala apenas te apruebe.
      </div>
      <style>{`
        @keyframes pendingPulse {
          0%, 100% { box-shadow: 0 0 0 0 color-mix(in oklab, var(--pa-accent, #fff) 50%, transparent); }
          50%      { box-shadow: 0 0 0 14px color-mix(in oklab, var(--pa-accent, #fff) 0%, transparent); }
        }
      `}</style>
    </div>
  );
}
