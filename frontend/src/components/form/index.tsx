// Primitivos de formulario reutilizables entre juegos.
//
// Antes vivían duplicados en RoomConfigEditor (Impostor), TuttiCreatePage y
// TuttiRoomPage. Centralizados acá para que cualquier juego nuevo arme su
// editor con las mismas piezas y un cambio de estilo se propague solo.

import { useState } from 'react';
import { Icon } from '@/components/Avatar';

// ============================================================================
// Stepper — input -/+ con número en el centro.
// ============================================================================
export function Stepper({
  value, onChange, min, max, disabled,
}: {
  value: number;
  onChange: (v: number) => void;
  min: number; max: number;
  disabled?: boolean;
}) {
  return (
    <div className="stepper">
      <button type="button" onClick={() => onChange(Math.max(min, value - 1))}
        disabled={disabled || value <= min}>−</button>
      <div className="stepper-val">{value}</div>
      <button type="button" onClick={() => onChange(Math.min(max, value + 1))}
        disabled={disabled || value >= max}>+</button>
      <style>{`
        .stepper {
          display: flex; align-items: center; gap: 8px;
          background: var(--surface-2); border: 1px solid var(--border);
          border-radius: 10px; padding: 4px 6px;
        }
        .stepper button {
          width: 32px; height: 32px; border-radius: 8px; border: 0;
          background: var(--surface-3); cursor: pointer; font-weight: 700;
          color: var(--text);
        }
        .stepper button:disabled { opacity: .4; cursor: not-allowed; }
        .stepper-val {
          flex: 1; text-align: center;
          font-family: var(--font-display); font-weight: 700; font-size: 1.1em;
        }
      `}</style>
    </div>
  );
}

// ============================================================================
// Switch — toggle on/off.
// ============================================================================
export function Switch({
  on, onChange, disabled, accent = 'var(--accent)',
}: {
  on: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  accent?: string;
}) {
  return (
    <button type="button" onClick={() => !disabled && onChange(!on)}
      aria-pressed={on} disabled={disabled}
      style={{
        width: 44, height: 26, borderRadius: 999, border: 0,
        cursor: disabled ? 'not-allowed' : 'pointer',
        background: on ? accent : 'color-mix(in oklab, var(--text-faint) 50%, transparent)',
        position: 'relative', transition: 'background .2s ease',
        opacity: disabled ? 0.5 : 1,
      }}>
      <div style={{
        position: 'absolute', top: 2, left: on ? 20 : 2,
        width: 22, height: 22, borderRadius: '50%', background: '#fff',
        transition: 'left .2s ease',
      }} />
    </button>
  );
}

// ============================================================================
// ToggleRow — fila con texto + switch a la derecha. Estándar para listas de
// opciones binarias en los editores de configuración.
// ============================================================================
export function ToggleRow({
  label, sub, on, onChange, disabled, accent,
}: {
  label: string;
  sub?: string;
  on: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  accent?: string;
}) {
  return (
    <div className="toggle-row">
      <div className="toggle-row-text">
        <div className="toggle-row-label">{label}</div>
        {sub && <div className="dim toggle-row-sub">{sub}</div>}
      </div>
      <Switch on={on} onChange={onChange} disabled={disabled} accent={accent} />
      <style>{`
        .toggle-row {
          display: flex; align-items: center; gap: 12px;
          padding: 10px 16px;
          border-top: 1px solid var(--border);
        }
        .toggle-row:first-of-type { border-top: 0; }
        .toggle-row-text { flex: 1; min-width: 0; }
        .toggle-row-label { font-weight: 700; font-size: .9em; }
        .toggle-row-sub { font-size: .78em; }
      `}</style>
    </div>
  );
}

// ============================================================================
// BlockIcon — caja redondeada con icono para encabezar secciones (P. ej.
// "Pistas para el impostor", "Categorías"). Reutilizable.
// ============================================================================
export function BlockIcon({
  icon, accent = 'var(--accent)',
}: { icon: 'bulb' | 'crown' | 'gear' | 'flag' | 'dice' | 'lock'; accent?: string }) {
  return (
    <div style={{
      width: 38, height: 38, borderRadius: 12,
      background: `color-mix(in oklab, ${accent} 14%, transparent)`,
      display: 'grid', placeItems: 'center', flex: 'none',
    }}>
      <Icon name={icon} size={20} color={accent} />
    </div>
  );
}

// ============================================================================
// SegmentedTabs — segmented control para elegir entre opciones mutuamente
// exclusivas (ej. modo letra random/manual, visibilidad public/private).
// ============================================================================
export function SegmentedTabs<T extends string>({
  value, options, onChange, disabled, accent = 'var(--accent)',
}: {
  value: T;
  options: { value: T; label: string; sub?: string; icon?: 'bulb'|'dice'|'lock'|'eye' }[];
  onChange: (v: T) => void;
  disabled?: boolean;
  accent?: string;
}) {
  return (
    <div className="seg-tabs">
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button type="button" key={opt.value}
            onClick={() => !disabled && onChange(opt.value)}
            disabled={disabled}
            className={'seg-tab' + (active ? ' active' : '')}
            style={active ? {
              background: `color-mix(in oklab, ${accent} 14%, transparent)`,
            } : undefined}>
            {opt.icon && (
              <Icon name={opt.icon} size={18}
                color={active ? accent : 'var(--text-faint)'} />
            )}
            <div style={{ textAlign: 'left' }}>
              <div style={{ fontWeight: 700 }}>{opt.label}</div>
              {opt.sub && <div className="dim" style={{ fontSize: '.76em' }}>{opt.sub}</div>}
            </div>
          </button>
        );
      })}
      <style>{`
        .seg-tabs {
          display: grid; grid-template-columns: 1fr 1fr;
          border-top: 1px solid var(--border);
        }
        .seg-tab {
          display: flex; align-items: center; gap: 10px; padding: 14px 16px;
          background: transparent; border: 0; color: var(--text); font: inherit;
          cursor: pointer; text-align: left;
        }
        .seg-tab + .seg-tab { border-left: 1px solid var(--border); }
        .seg-tab:hover:not(:disabled) {
          background: color-mix(in oklab, var(--surface-2) 40%, transparent);
        }
        .seg-tab:disabled { opacity: .5; cursor: not-allowed; }
      `}</style>
    </div>
  );
}

// ============================================================================
// CategoryListEditor — lista editable con drag-via-arrows (sin libs externas).
// Add / remove / mover↑ / mover↓. Lo usan TuttiCreatePage y TuttiLobbyConfigEditor.
// ============================================================================
export function CategoryListEditor({
  value, onChange, disabled, accent = 'var(--accent)', max = 20,
}: {
  value: string[];
  onChange: (next: string[]) => void;
  disabled?: boolean;
  accent?: string;
  max?: number;
}) {
  const [draft, setDraft] = useState('');
  const [err, setErr] = useState<string | null>(null);

  const add = () => {
    const v = draft.trim();
    if (!v) return;
    if (value.length >= max) { setErr(`Máximo ${max} categorías`); return; }
    if (value.some((c) => c.toLowerCase() === v.toLowerCase())) {
      setErr('Esa categoría ya está'); return;
    }
    onChange([...value, v]);
    setDraft(''); setErr(null);
  };
  const remove = (i: number) => onChange(value.filter((_, idx) => idx !== i));
  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= value.length) return;
    const next = [...value];
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  };

  return (
    <div className="cat-editor">
      <div className="cat-list">
        {value.map((c, i) => (
          <div key={`${c}-${i}`} className="cat-row">
            <div className="cat-num" style={{ background: `color-mix(in oklab, ${accent} 14%, var(--surface-3))`, color: accent }}>
              {i + 1}
            </div>
            <div className="cat-name">{c}</div>
            <div className="cat-actions">
              <button type="button" onClick={() => move(i, -1)}
                disabled={disabled || i === 0} title="Subir">↑</button>
              <button type="button" onClick={() => move(i, 1)}
                disabled={disabled || i === value.length - 1} title="Bajar">↓</button>
              <button type="button" onClick={() => remove(i)} disabled={disabled || value.length <= 1}
                className="danger" title="Eliminar">
                <Icon name="close" size={14} color="currentColor" />
              </button>
            </div>
          </div>
        ))}
      </div>
      <div className="cat-add">
        <input className="input" value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }}
          placeholder="Nueva categoría" maxLength={50} disabled={disabled} />
        <button type="button" className="btn ghost" onClick={add}
          disabled={disabled || !draft.trim()}>
          <Icon name="plus" size={16} color="var(--text)" /> Agregar
        </button>
      </div>
      {err && <div className="dim" style={{ fontSize: '.78em', color: 'var(--bad)' }}>{err}</div>}

      <style>{`
        .cat-editor { display: flex; flex-direction: column; gap: 10px; }
        .cat-list { display: flex; flex-direction: column; gap: 6px; }
        .cat-row {
          display: flex; align-items: center; gap: 10px; padding: 8px 12px;
          background: var(--surface-2); border: 1px solid var(--border);
          border-radius: 10px;
        }
        .cat-num {
          width: 24px; height: 24px; border-radius: 8px;
          display: grid; place-items: center;
          font-weight: 700; font-size: .74em;
        }
        .cat-name { flex: 1; font-weight: 600; }
        .cat-actions { display: flex; gap: 4px; align-items: center; }
        .cat-actions button {
          width: 28px; height: 28px; border-radius: 8px;
          display: grid; place-items: center;
          background: var(--surface-3); border: 1px solid var(--border);
          color: var(--text-dim); cursor: pointer; font-size: .85em; font-weight: 700;
        }
        .cat-actions button:hover:not(:disabled) { color: var(--text); border-color: ${accent}; }
        .cat-actions button.danger:hover:not(:disabled) { color: var(--bad); border-color: var(--bad); }
        .cat-actions button:disabled { opacity: .35; cursor: not-allowed; }
        .cat-add { display: flex; gap: 8px; }
        .cat-add .input { flex: 1; }
        .cat-add .btn { width: auto; padding: 0 14px; flex: none; }
      `}</style>
    </div>
  );
}
