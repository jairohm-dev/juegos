import { Icon } from './Avatar';

/**
 * InviteTile — "casillero" cuadrado con + grande, para sumar al final del
 * grid de jugadores como llamada a la acción "invitar a alguien". Reutilizable
 * entre juegos: cada uno pasa su `accent` color.
 *
 * El comportamiento al click se delega al caller (típicamente copiar el invite
 * link al portapapeles). Aquí sólo se renderiza el control.
 */
export function InviteTile({
  onClick, accent = 'var(--accent)', label = 'Invitar', size = 60,
}: {
  onClick: () => void;
  accent?: string;
  label?: string;
  size?: number;
}) {
  const tileW = Math.max(size + 12, 72);
  return (
    <button type="button" onClick={onClick}
      aria-label={label} title={label}
      style={{
        flex: 'none', width: tileW, background: 'transparent', border: 0,
        cursor: 'pointer', padding: 0, color: 'inherit', textAlign: 'center',
      }}>
      <div className="invite-tile-box" style={{
        width: size, height: size,
        borderColor: `color-mix(in oklab, ${accent} 60%, var(--border))`,
        background: `color-mix(in oklab, ${accent} 10%, transparent)`,
        margin: '0 auto',
      }}>
        <Icon name="plus" size={Math.round(size * 0.45)} color={accent} />
      </div>
      <div style={{ fontSize: '.78em', fontWeight: 700, marginTop: 7 }}>{label}</div>

      <style>{`
        .invite-tile-box {
          border-radius: 16px;
          border: 2px dashed;
          display: grid; place-items: center;
          transition: background .15s ease, border-color .15s ease, transform .15s ease;
        }
        button:hover .invite-tile-box {
          transform: scale(1.04);
          border-color: ${accent};
          background: color-mix(in oklab, ${accent} 22%, transparent);
        }
      `}</style>
    </button>
  );
}
