import { useEffect, useState } from 'react';
import { categoriesApi } from '@/api/endpoints';
import type { CategoryResponse } from '@/api/types';
import { Icon } from './Avatar';

export interface RoomConfigValue {
  name: string;
  max_players: number;
  impostors_count: number;
  discussion_rounds: number;
  hint_show_category: boolean;
  hint_show_first_letter: boolean;
  hint_show_letter_count: boolean;
  hint_show_word_hints: boolean;
  visibility: 'public' | 'private';
  private_mode: 'approval' | 'pin';
  pin: string; // sólo se envía si cambias el pin
  is_betting: boolean;
  bet_amount: number;
  bet_currency: string;
  category_ids: string[];
}

interface Props {
  value: RoomConfigValue;
  onChange: (v: RoomConfigValue) => void;
  /** Si false todo se muestra deshabilitado (vista de no-admin). */
  editable?: boolean;
  /** Si true, oculta el campo "Nombre" (ya hay otro arriba). */
  hideName?: boolean;
}

/**
 * Editor reusable de la configuración de sala. Se usa en CreateRoomPage
 * (todo editable, sin pre-fill) y en LobbyView (admin edita, no-admin ve).
 */
export function RoomConfigEditor({ value, onChange, editable = true, hideName = false }: Props) {
  const v = value;
  const upd = (patch: Partial<RoomConfigValue>) => onChange({ ...v, ...patch });
  const canTwo = v.max_players >= 6;

  const [cats, setCats] = useState<CategoryResponse[]>([]);
  useEffect(() => { categoriesApi.list().then(setCats).catch(() => {}); }, []);

  // "Todas las categorías" = el set incluye TODAS las categorías disponibles.
  const allCategoriesOn = cats.length > 0 && cats.every((c) => v.category_ids.includes(c.id));

  // Si subo a 2 impostores pero el max ya no permite, forzar a 1
  useEffect(() => {
    if (!canTwo && v.impostors_count === 2) upd({ impostors_count: 1 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [canTwo]);

  const toggleCat = (id: string) => {
    if (!editable) return;
    const next = v.category_ids.includes(id)
      ? v.category_ids.filter((x) => x !== id)
      : [...v.category_ids, id];
    upd({ category_ids: next });
  };

  return (
    <div className="stack" style={{ gap: 13, opacity: editable ? 1 : 0.96 }}>
      {!hideName && (
        <div className="field">
          <label>Nombre de la sala</label>
          <input
            className="input"
            value={v.name}
            disabled={!editable}
            maxLength={24}
            onChange={(e) => upd({ name: e.target.value })}
          />
        </div>
      )}

      {/* Categorías: toggle "Todas" + grid si se quiere personalizar */}
      <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
        <div className="row-toggle" style={{ padding: '15px 16px' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 11 }}>
            <BlockIcon icon="dice" />
            <div>
              <div style={{ fontWeight: 700, fontSize: '.96em' }}>Todas las categorías</div>
              <div className="dim" style={{ fontSize: '.78em' }}>
                {allCategoriesOn ? 'Palabra al azar de cualquier tema' : 'Elige los temas permitidos'}
              </div>
            </div>
          </div>
          <Switch
            on={allCategoriesOn}
            disabled={!editable || cats.length === 0}
            onChange={() => {
              if (allCategoriesOn) {
                upd({ category_ids: [] }); // OFF → vacío para que elija
              } else {
                upd({ category_ids: cats.map((c) => c.id) }); // ON → todas
              }
            }}
          />
        </div>

        {!allCategoriesOn && (
          <div style={{ padding: '0 16px 16px' }}>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 9 }}>
              {cats.map((c) => {
                const on = v.category_ids.includes(c.id);
                return (
                  <button
                    type="button" key={c.id} disabled={!editable}
                    onClick={() => toggleCat(c.id)}
                    style={{
                      position: 'relative', height: 70, borderRadius: 14, overflow: 'hidden', textAlign: 'left',
                      border: `1.5px solid ${on ? 'var(--accent)' : 'var(--border)'}`,
                      background: `linear-gradient(150deg, color-mix(in oklab, var(--accent) 22%, var(--surface-2)), var(--surface-2))`,
                      cursor: editable ? 'pointer' : 'not-allowed',
                      opacity: editable ? 1 : 0.7,
                    }}>
                    {on && (
                      <div style={{
                        position: 'absolute', left: 8, top: 8, width: 18, height: 18, borderRadius: '50%',
                        background: 'var(--accent)', display: 'grid', placeItems: 'center',
                      }}>
                        <Icon name="check" size={12} color="#fff" stroke={3} />
                      </div>
                    )}
                    <div style={{
                      position: 'absolute', left: 10, bottom: 8,
                      fontFamily: 'var(--font-display)', fontWeight: 700, fontSize: '.86em',
                      textShadow: '0 1px 6px #000a',
                    }}>{c.name}</div>
                  </button>
                );
              })}
            </div>
            {editable && v.category_ids.length === 0 && (
              <div style={{ color: 'var(--warn)', fontSize: '.78em', marginTop: 10 }}>
                Selecciona al menos una categoría.
              </div>
            )}
          </div>
        )}
      </div>

      {/* Jugadores máximos */}
      <InlineRow icon="users" title="Jugadores máximos" sub="De 3 a 25">
        <Stepper value={v.max_players} set={(n) => upd({ max_players: n })} min={3} max={25} disabled={!editable} />
      </InlineRow>

      {/* Impostores */}
      <InlineRow icon="eye" title="Impostores" sub={canTwo ? 'De 1 a 2' : '1 (≥6 jugadores para 2)'}>
        <Stepper value={v.impostors_count} set={(n) => upd({ impostors_count: n })} min={1} max={canTwo ? 2 : 1} disabled={!editable} />
      </InlineRow>

      {/* Rondas */}
      <InlineRow icon="chat" title="Rondas de discusión" sub="Vueltas de pistas antes de votar">
        <Stepper value={v.discussion_rounds} set={(n) => upd({ discussion_rounds: n })} min={1} max={5} disabled={!editable} />
      </InlineRow>

      {/* Pistas */}
      <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 11, padding: '15px 16px 6px' }}>
          <BlockIcon icon="bulb" />
          <div>
            <div style={{ fontWeight: 700, fontSize: '.96em' }}>Pistas para el impostor</div>
            <div className="dim" style={{ fontSize: '.78em' }}>Qué ayudas recibe quien no sabe la palabra</div>
          </div>
        </div>
        <div style={{ padding: '0 16px 6px' }}>
          <ToggleRow label="Pista de la palabra" sub="Una palabra clave (recomendado)"
            on={v.hint_show_word_hints} disabled={!editable}
            onChange={(b) => upd({ hint_show_word_hints: b })} />
          <ToggleRow label="Categoría" sub="Sabrá el tema"
            on={v.hint_show_category} disabled={!editable}
            onChange={(b) => upd({ hint_show_category: b })} />
          <ToggleRow label="Letra inicial" sub="Verá con qué letra empieza"
            on={v.hint_show_first_letter} disabled={!editable}
            onChange={(b) => upd({ hint_show_first_letter: b })} />
          <ToggleRow label="Número de letras" sub="Verá cuántas tiene"
            on={v.hint_show_letter_count} disabled={!editable}
            onChange={(b) => upd({ hint_show_letter_count: b })} />
        </div>
      </div>

      {/* Privacidad */}
      <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
        <div className="row-toggle" style={{ padding: '15px 16px' }}>
          <div>
            <div style={{ fontWeight: 700 }}>Sala privada</div>
            <div className="dim" style={{ fontSize: '.78em' }}>Sólo entran con código + permiso</div>
          </div>
          <Switch on={v.visibility === 'private'} disabled={!editable}
            onChange={() => upd({ visibility: v.visibility === 'private' ? 'public' : 'private' })} />
        </div>
        {v.visibility === 'private' && (
          <div style={{ padding: '0 16px 16px' }}>
            <div style={{ display: 'flex', gap: 8, marginBottom: 12 }}>
              <button type="button" disabled={!editable}
                onClick={() => upd({ private_mode: 'approval' })}
                className={'chip' + (v.private_mode === 'approval' ? ' on' : '')}
                style={{ cursor: editable ? 'pointer' : 'not-allowed' }}>Aprobación</button>
              <button type="button" disabled={!editable}
                onClick={() => upd({ private_mode: 'pin' })}
                className={'chip' + (v.private_mode === 'pin' ? ' on' : '')}
                style={{ cursor: editable ? 'pointer' : 'not-allowed' }}>PIN</button>
            </div>
            {v.private_mode === 'pin' && (
              <input
                className="input"
                value={v.pin}
                disabled={!editable}
                onChange={(e) => upd({ pin: e.target.value })}
                placeholder="PIN (4-8 dígitos)"
                minLength={4} maxLength={8}
              />
            )}
          </div>
        )}
      </div>

      {/* Apuestas */}
      <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
        <div className="row-toggle" style={{ padding: '15px 16px' }}>
          <div>
            <div style={{ fontWeight: 700 }}>Apuestas</div>
            <div className="dim" style={{ fontSize: '.78em' }}>Cada jugador apuesta el mismo monto</div>
          </div>
          <Switch on={v.is_betting} disabled={!editable}
            onChange={() => upd({ is_betting: !v.is_betting })} />
        </div>
        {v.is_betting && (
          <div style={{ padding: '0 16px 16px', display: 'flex', gap: 10 }}>
            <input
              className="input"
              type="number" min={10} max={1000}
              value={v.bet_amount}
              disabled={!editable}
              onChange={(e) => upd({ bet_amount: parseFloat(e.target.value || '0') })}
            />
            <select
              className="input"
              value={v.bet_currency}
              disabled={!editable}
              onChange={(e) => upd({ bet_currency: e.target.value })}
              style={{ width: 120 }}
            >
              <option value="PEN">PEN</option>
              <option value="USD">USD</option>
              <option value="EUR">EUR</option>
              <option value="MXN">MXN</option>
            </select>
          </div>
        )}
      </div>
    </div>
  );
}

// InlineRow: icon + title/sub a la izquierda, action (stepper) a la derecha.
function InlineRow({ icon, title, sub, children }: { icon: any; title: string; sub: string; children: React.ReactNode }) {
  return (
    <div className="card" style={{
      display: 'flex', alignItems: 'center', gap: 12,
      padding: '14px 16px', flexWrap: 'wrap',
    }}>
      <BlockIcon icon={icon} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{ fontWeight: 700, fontSize: '.96em' }}>{title}</div>
        <div className="dim" style={{ fontSize: '.78em' }}>{sub}</div>
      </div>
      <div style={{ flex: 'none' }}>{children}</div>
    </div>
  );
}

function Block({ icon, title, sub, children }: { icon: any; title: string; sub: string; children: React.ReactNode }) {
  return (
    <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 11, padding: '15px 16px' }}>
        <BlockIcon icon={icon} />
        <div style={{ flex: 1 }}>
          <div style={{ fontWeight: 700, fontSize: '.96em' }}>{title}</div>
          <div className="dim" style={{ fontSize: '.78em' }}>{sub}</div>
        </div>
      </div>
      <div style={{ padding: '0 16px 16px' }}>{children}</div>
    </div>
  );
}

function BlockIcon({ icon }: { icon: any }) {
  return (
    <div style={{
      width: 34, height: 34, borderRadius: 10, flex: 'none',
      display: 'grid', placeItems: 'center', background: 'var(--surface-3)',
    }}>
      <Icon name={icon} size={18} color="var(--accent)" />
    </div>
  );
}

function Stepper({ value, set, min, max, disabled }: { value: number; set: (v: number) => void; min: number; max: number; disabled?: boolean }) {
  return (
    <div className="stepper" style={{ opacity: disabled ? 0.6 : 1 }}>
      <button type="button" disabled={disabled || value <= min} onClick={() => set(Math.max(min, value - 1))}>−</button>
      <div className="val">{value}</div>
      <button type="button" disabled={disabled || value >= max} onClick={() => set(Math.min(max, value + 1))}>+</button>
    </div>
  );
}

function Switch({ on, onChange, disabled }: { on: boolean; onChange: () => void; disabled?: boolean }) {
  return (
    <button
      type="button"
      className={'switch' + (on ? ' on' : '')}
      disabled={disabled}
      onClick={onChange}
      style={{ opacity: disabled ? 0.5 : 1, cursor: disabled ? 'not-allowed' : 'pointer' }}
    />
  );
}

function ToggleRow({ label, sub, on, disabled, onChange }: { label: string; sub: string; on: boolean; disabled?: boolean; onChange: (v: boolean) => void }) {
  return (
    <div className="row-toggle">
      <div>
        <div style={{ fontWeight: 600 }}>{label}</div>
        <div className="dim" style={{ fontSize: '.78em' }}>{sub}</div>
      </div>
      <Switch on={on} disabled={disabled} onChange={() => onChange(!on)} />
    </div>
  );
}
