import { useEffect } from 'react';
import { Icon } from './Avatar';

interface Props {
  open: boolean;
  title: string;
  message: string | React.ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: 'default' | 'danger';
  onConfirm: () => void;
  onCancel: () => void;
}

/**
 * Modal de confirmación reusable. Overlay sobre toda la app, con backdrop blur.
 * Maneja Esc para cancelar y Enter para confirmar.
 */
export function ConfirmDialog({
  open, title, message,
  confirmLabel = 'Confirmar',
  cancelLabel  = 'Cancelar',
  variant = 'default',
  onConfirm, onCancel,
}: Props) {
  useEffect(() => {
    if (!open) return;
    const handle = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.preventDefault(); onCancel(); }
      if (e.key === 'Enter')  { e.preventDefault(); onConfirm(); }
    };
    window.addEventListener('keydown', handle);
    return () => window.removeEventListener('keydown', handle);
  }, [open, onConfirm, onCancel]);

  if (!open) return null;

  return (
    <div className="cd-overlay" onClick={onCancel}>
      <div className="cd-bg" />
      <div className="cd-modal glass-card" onClick={(e) => e.stopPropagation()}>
        <div className="cd-icon">
          <Icon name={variant === 'danger' ? 'flag' : 'bulb'}
            size={28}
            color={variant === 'danger' ? 'var(--bad)' : 'var(--accent)'} />
        </div>
        <h3 className="cd-title">{title}</h3>
        <div className="cd-message">{message}</div>
        <div className="cd-actions">
          <button type="button" className="btn ghost" onClick={onCancel}>{cancelLabel}</button>
          <button type="button"
            className={'btn ' + (variant === 'danger' ? 'danger' : '')}
            onClick={onConfirm}>{confirmLabel}</button>
        </div>
      </div>
      <style>{`
        .cd-overlay{
          position:fixed; inset:0; z-index:80;
          display:grid; place-items:center;
          padding:20px;
        }
        .cd-bg{
          position:absolute; inset:0;
          background:rgba(8, 8, 11, 0.78);
          backdrop-filter:blur(8px);
          animation:cdFade .2s ease-out both;
        }
        .cd-modal{
          position:relative;
          width:100%; max-width:380px;
          padding:24px;
          text-align:center;
          animation:cdPop .25s cubic-bezier(.3,1.3,.5,1) both;
        }
        .cd-icon{
          width:56px; height:56px; border-radius:18px;
          margin:0 auto 14px;
          display:grid; place-items:center;
          background:color-mix(in oklab, var(--accent) 14%, transparent);
        }
        .cd-title{
          font-family:var(--font-display); font-weight:700;
          font-size:1.3em; margin:0 0 8px;
        }
        .cd-message{
          color:var(--text-dim); font-size:.92em; line-height:1.5;
          margin-bottom:20px;
        }
        .cd-actions{
          display:grid; grid-template-columns:1fr 1fr; gap:10px;
        }
        @keyframes cdFade { from{opacity:0;} to{opacity:1;} }
        @keyframes cdPop {
          from { opacity:0; transform:translateY(8px) scale(.96); }
          to   { opacity:1; transform:none; }
        }
      `}</style>
    </div>
  );
}
