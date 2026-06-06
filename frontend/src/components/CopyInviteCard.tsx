import { useState } from 'react';
import { Icon } from './Avatar';

/**
 * CopyInviteCard — botón-card que copia la URL al portapapeles y muestra un
 * estado "¡Enlace copiado!" durante 1.8s. Reutilizable entre juegos.
 *
 * El caller pasa la URL completa (típicamente `absoluteUrl(room.invite_link)`).
 * Si por algún motivo el clipboard falla (Safari sin user gesture, https
 * estricto, etc.), no cambia el estado a copied y queda el texto original.
 */
export function CopyInviteCard({
  url, accent = 'var(--accent)', label = 'Copiar enlace',
}: {
  url: string;
  accent?: string;
  label?: string;
}) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {}
  };

  return (
    <button type="button" onClick={copy} className="card"
      style={{
        display: 'flex', alignItems: 'center', gap: 10, padding: 12,
        cursor: 'pointer', width: '100%', textAlign: 'left',
        transition: 'border-color .2s ease',
        borderColor: copied ? 'var(--ok)' : 'var(--border)',
      }}>
      <Icon name={copied ? 'check' : 'copy'} size={20}
        color={copied ? 'var(--ok)' : accent}
        stroke={copied ? 3 : 2} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{ fontWeight: 700 }}>{copied ? '¡Enlace copiado!' : label}</div>
        <div className="dim" style={{
          fontSize: '.78em', wordBreak: 'break-all',
          overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
        }}>{url}</div>
      </div>
    </button>
  );
}
