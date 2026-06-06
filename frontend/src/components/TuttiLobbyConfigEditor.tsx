import { useEffect, useMemo, useState } from 'react';
import { tuttiApi } from '@/api/endpoints';
import { Icon } from '@/components/Avatar';
import { ApiException } from '@/api/client';
import { Stepper, ToggleRow, BlockIcon, SegmentedTabs, CategoryListEditor } from '@/components/form';
import { TuttiRoomConfigSummary } from '@/components/TuttiRoomConfigSummary';
import type { TuttiRoomResponse, TuttiLetterMode, TuttiPrivateMode } from '@/api/types';

/**
 * TuttiLobbyConfigEditor — espejo de LobbyConfigEditor (Impostor) pero para
 * Tutti Frutti. Misma idea: dentro del lobby de la sala se muestra el editor
 * inline, con auto-guardado en el blur de cada campo. Si no eres admin se
 * muestra todo deshabilitado (vista de "solo lectura amigable").
 *
 * Comparte primitivos con el del Impostor (Stepper / ToggleRow / Switch /
 * CategoryListEditor) — sólo cambian los campos del modelo y el accent.
 */
const TUTTI_ACCENT = '#ffb020';

interface Props {
  room: TuttiRoomResponse;
  isOwner: boolean;
  onSaved: (r: TuttiRoomResponse) => void;
}

interface DraftConfig {
  name: string;
  max_players: number;
  total_rounds: number;
  letter_mode: TuttiLetterMode;
  categories: string[];
  visibility: 'public' | 'private';
  private_mode: TuttiPrivateMode;
  pin: string;       // sólo se envía cuando cambia
}

const fromRoom = (r: TuttiRoomResponse): DraftConfig => ({
  name: r.name,
  max_players: r.max_players,
  total_rounds: r.total_rounds,
  letter_mode: r.letter_mode,
  categories: r.categories,
  visibility: r.visibility,
  private_mode: r.private_mode ?? 'approval',
  pin: '',
});

export function TuttiLobbyConfigEditor({ room, isOwner, onSaved }: Props) {
  // No-admin: misma vista que el Impostor — un resumen compacto y bonito.
  // Sin formulario, sin campos deshabilitados, sin ruido.
  if (!isOwner) {
    return <TuttiRoomConfigSummary room={room} />;
  }

  // El form se hidrata cuando llega un room nuevo (id distinto o updated_at).
  const [draft, setDraft] = useState<DraftConfig>(() => fromRoom(room));
  const [err, setErr] = useState<string | null>(null);
  const [savedAt, setSavedAt] = useState<number | null>(null);
  const editable = isOwner;

  useEffect(() => { setDraft(fromRoom(room)); }, [room.id, room.code]);

  // ¿Hay cambios sin guardar respecto del servidor?
  const dirty = useMemo(() => {
    const src = fromRoom(room);
    return (
      draft.name        !== src.name        ||
      draft.max_players !== src.max_players ||
      draft.total_rounds!== src.total_rounds||
      draft.letter_mode !== src.letter_mode ||
      draft.visibility  !== src.visibility  ||
      draft.private_mode !== src.private_mode ||
      draft.pin !== ''  ||
      JSON.stringify(draft.categories) !== JSON.stringify(src.categories)
    );
  }, [draft, room]);

  const save = async () => {
    if (!editable || !dirty) return;
    setErr(null);
    try {
      const patch: Parameters<typeof tuttiApi.update>[1] = {
        name:         draft.name,
        max_players:  draft.max_players,
        total_rounds: draft.total_rounds,
        letter_mode:  draft.letter_mode,
        categories:   draft.categories,
        visibility:   draft.visibility,
      };
      if (draft.visibility === 'private') {
        patch.private_mode = draft.private_mode;
        if (draft.private_mode === 'pin' && draft.pin) {
          patch.pin = draft.pin;
        }
      }
      const updated = await tuttiApi.update(room.id, patch);
      onSaved(updated);
      setSavedAt(Date.now());
      // Limpia PIN draft tras guardar (no queremos guardarlo en cliente).
      setDraft({ ...draft, pin: '' });
    } catch (e) {
      if (e instanceof ApiException) setErr(e.message);
      else setErr('No se pudo guardar');
    }
  };

  const upd = (patch: Partial<DraftConfig>) => setDraft({ ...draft, ...patch });
  const justSaved = savedAt !== null && Date.now() - savedAt < 2200;

  return (
    <div className="stack" style={{ gap: 12 }}>
      {/* Sticky save-bar: aparece arriba con un highlight cuando hay cambios
          sin guardar. Así el admin nunca tiene que scrollear hasta el fondo. */}
      {(dirty || justSaved) && (
        <div className="tutti-savebar" style={{
          background: justSaved
            ? 'color-mix(in oklab, var(--ok) 18%, var(--surface-1))'
            : `color-mix(in oklab, ${TUTTI_ACCENT} 16%, var(--surface-1))`,
          borderColor: justSaved
            ? 'color-mix(in oklab, var(--ok) 50%, var(--border))'
            : `color-mix(in oklab, ${TUTTI_ACCENT} 50%, var(--border))`,
        }}>
          <div style={{ flex: 1, fontWeight: 700, fontSize: '.92em' }}>
            {justSaved ? '✓ Guardado' : 'Tienes cambios sin guardar'}
          </div>
          <button type="button"
            className="btn"
            onClick={save}
            disabled={!dirty}
            style={{
              width: 'auto', padding: '8px 18px', flex: 'none',
              background: TUTTI_ACCENT, color: '#3d2200',
            }}>
            {justSaved ? <><Icon name="check" size={16} color="#3d2200" stroke={3} /> Listo</> : 'Guardar cambios'}
          </button>
          <style>{`
            .tutti-savebar {
              position: sticky; top: 0; z-index: 4;
              display: flex; align-items: center; gap: 10px;
              padding: 10px 14px;
              border: 1px solid;
              border-radius: 12px;
              backdrop-filter: blur(6px);
              animation: tuttiSaveBarIn .22s ease-out;
            }
            @keyframes tuttiSaveBarIn {
              from { opacity: 0; transform: translateY(-4px); }
              to   { opacity: 1; transform: none; }
            }
          `}</style>
        </div>
      )}

      {/* Nombre */}
      <div className="card" style={{ padding: 14 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 11 }}>
          <BlockIcon icon="flag" accent={TUTTI_ACCENT} />
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ fontWeight: 700, fontSize: '.96em' }}>Nombre de la sala</div>
            <input className="input"
              value={draft.name}
              onChange={(e) => upd({ name: e.target.value })}
              maxLength={80} disabled={!editable}
              placeholder="Nombre"
              style={{ marginTop: 8 }} />
          </div>
        </div>
      </div>

      {/* Jugadores y rondas */}
      <div className="card" style={{ padding: 14 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 11 }}>
          <BlockIcon icon="crown" accent={TUTTI_ACCENT} />
          <div style={{ flex: 1 }}>
            <div style={{ fontWeight: 700, fontSize: '.96em' }}>Jugadores y rondas</div>
            <div className="dim" style={{ fontSize: '.78em' }}>Mínimo 3 jugadores activos para iniciar</div>
          </div>
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10, marginTop: 12 }}>
          <div className="field">
            <label>Jugadores máximos</label>
            <Stepper value={draft.max_players} min={3} max={25}
              disabled={!editable}
              onChange={(v) => upd({ max_players: v })} />
          </div>
          <div className="field">
            <label>Rondas</label>
            <Stepper value={draft.total_rounds} min={1} max={10}
              disabled={!editable}
              onChange={(v) => upd({ total_rounds: v })} />
          </div>
        </div>
      </div>

      {/* Modo letra */}
      <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 11, padding: '15px 16px 6px' }}>
          <BlockIcon icon="dice" accent={TUTTI_ACCENT} />
          <div>
            <div style={{ fontWeight: 700, fontSize: '.96em' }}>¿Cómo se elige la letra?</div>
            <div className="dim" style={{ fontSize: '.78em' }}>Una letra distinta por ronda</div>
          </div>
        </div>
        <SegmentedTabs<TuttiLetterMode>
          value={draft.letter_mode}
          onChange={(v) => upd({ letter_mode: v })}
          disabled={!editable}
          accent={TUTTI_ACCENT}
          options={[
            { value: 'random', label: 'Aleatoria', sub: 'La app elige', icon: 'dice' },
            { value: 'manual', label: 'Yo elijo',  sub: 'Admin la tipea', icon: 'bulb' },
          ]}
        />
      </div>

      {/* Categorías */}
      <div className="card" style={{ padding: 14 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 11 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 11 }}>
            <BlockIcon icon="bulb" accent={TUTTI_ACCENT} />
            <div>
              <div style={{ fontWeight: 700, fontSize: '.96em' }}>Categorías</div>
              <div className="dim" style={{ fontSize: '.78em' }}>Usa las flechas para reordenar</div>
            </div>
          </div>
          <span className="chip">{draft.categories.length}</span>
        </div>
        <div style={{ marginTop: 12 }}>
          <CategoryListEditor
            value={draft.categories}
            onChange={(next) => upd({ categories: next })}
            disabled={!editable}
            accent={TUTTI_ACCENT}
          />
        </div>
      </div>

      {/* Privacidad */}
      <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
        <ToggleRow
          label="Sala privada"
          sub="Aparece en la pestaña 'Privadas' (no en pública)"
          on={draft.visibility === 'private'}
          disabled={!editable}
          accent={TUTTI_ACCENT}
          onChange={(b) => upd({ visibility: b ? 'private' : 'public' })}
        />
        {draft.visibility === 'private' && (
          <>
            <SegmentedTabs<TuttiPrivateMode>
              value={draft.private_mode}
              onChange={(v) => upd({ private_mode: v })}
              disabled={!editable}
              accent={TUTTI_ACCENT}
              options={[
                { value: 'approval', label: 'Aprobación', sub: 'El admin acepta', icon: 'lock' },
                { value: 'pin',      label: 'PIN',        sub: 'Compartes un PIN', icon: 'eye' },
              ]}
            />
            {draft.private_mode === 'pin' && (
              <div style={{ padding: '12px 16px', borderTop: '1px solid var(--border)' }}>
                <label className="dim" style={{ fontSize: '.78em', fontWeight: 600 }}>
                  {room.private_mode === 'pin'
                    ? 'Nuevo PIN (déjalo vacío para mantener el actual)'
                    : 'Define un PIN (4–8 caracteres)'}
                </label>
                <input className="input" value={draft.pin}
                  onChange={(e) => upd({ pin: e.target.value.slice(0, 8) })}
                  placeholder="1234" maxLength={8}
                  disabled={!editable}
                  style={{ marginTop: 6 }} />
              </div>
            )}
          </>
        )}
      </div>

      {err && <div className="error">{err}</div>}

      {/* Botón guardar de fondo eliminado intencionalmente — el save-bar
          sticky de arriba cubre el caso "tengo cambios y quiero guardar". */}
    </div>
  );
}
