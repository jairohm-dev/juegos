import { useEffect, useState } from 'react';
import { Icon } from '@/components/Avatar';

/**
 * PinPromptModal — modal compartido entre todos los juegos para pedir el PIN
 * de una sala privada. La idea es que cada juego sólo le pase su `accent` y
 * el nombre de la sala; el modal no sabe de qué juego se trata.
 *
 * `onSubmit` debe ser un async que tire si el PIN no funciona (el modal
 * captura el error y lo muestra en línea). Si resuelve OK, el padre debe
 * encargarse de cerrar el modal (seteando `open` a false).
 */
interface Props {
  open: boolean;
  accent: string;
  roomName: string;
  onSubmit: (pin: string) => Promise<void>;
  onCancel: () => void;
}

export function PinPromptModal({ open, accent, roomName, onSubmit, onCancel }: Props) {
  const [pin, setPin] = useState('');
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) { setPin(''); setErr(null); setBusy(false); }
  }, [open]);

  if (!open) return null;

  const submit = async () => {
    if (!pin) return;
    setBusy(true); setErr(null);
    try {
      await onSubmit(pin);
    } catch (e) {
      const msg = e instanceof Error ? e.message : 'No se pudo unir';
      setErr(/pin/i.test(msg) ? 'PIN incorrecto' : msg);
      setBusy(false);
    }
  };

  return (
    <div className="pin-modal-bg" onClick={() => !busy && onCancel()}>
      <div className="pin-modal" onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <Icon name="lock" size={18} color={accent} />
          <div style={{ fontWeight: 700 }}>PIN requerido</div>
        </div>
        <div className="dim" style={{ fontSize: '.82em', marginTop: 4 }}>
          "{roomName}" — ingresa el PIN que te compartió el admin.
        </div>
        <input className="input" autoFocus
          value={pin}
          onChange={(e) => setPin(e.target.value.slice(0, 8))}
          onKeyDown={(e) => { if (e.key === 'Enter' && !busy) void submit(); }}
          placeholder="1234" maxLength={8} inputMode="numeric"
          style={{ marginTop: 14, textAlign: 'center', letterSpacing: '.3em', fontSize: '1.2em' }} />
        {err && <div className="error" style={{ marginTop: 10 }}>{err}</div>}
        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          <button type="button" className="btn ghost" style={{ flex: 1 }}
            onClick={onCancel} disabled={busy}>Cancelar</button>
          <button type="button" className="btn" style={{ flex: 1, background: accent, color: '#1a1100' }}
            onClick={() => void submit()} disabled={busy || !pin}>
            {busy ? '...' : 'Entrar'}
          </button>
        </div>
      </div>
      <style>{`
        .pin-modal-bg {
          position:fixed; inset:0; background:rgba(0,0,0,.55); backdrop-filter:blur(4px);
          display:grid; place-items:center; z-index:50; padding:20px;
          animation: pinFadeIn .15s ease;
        }
        .pin-modal {
          background:var(--surface-1); border:1px solid var(--border); border-radius:var(--radius);
          padding:18px; width:100%; max-width:340px;
          animation: pinPop .18s cubic-bezier(.2,.9,.3,1.2);
        }
        @keyframes pinFadeIn { from { opacity:0; } to { opacity:1; } }
        @keyframes pinPop { from { transform: scale(.9); opacity:0; } to { transform:none; opacity:1; } }
      `}</style>
    </div>
  );
}
