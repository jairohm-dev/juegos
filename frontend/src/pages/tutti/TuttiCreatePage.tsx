import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { tuttiApi } from '@/api/endpoints';
import { Icon } from '@/components/Avatar';
import { ApiException } from '@/api/client';

const DEFAULT_CATEGORIES = ['País', 'Nombre', 'Color', 'Fruta'];

/**
 * TuttiCreatePage — formulario de creación de sala Tutti Frutti.
 *
 * Decisiones del producto:
 *   - Modo letra default: "random" (la app elige). Manual el admin tipea la
 *     letra antes de cada ronda.
 *   - Categorías por defecto las clásicas (País/Nombre/Color/Fruta).
 *     El admin puede agregar, eliminar y reordenar (drag al modo simple por
 *     ahora: dos botones por categoría — subir y bajar — para no caer en una
 *     dep de lib externa para drag).
 *   - Min 3, max 25 jugadores; 1-10 rondas.
 */
export function TuttiCreatePage() {
  const nav = useNavigate();
  const [name, setName] = useState('');
  const [maxPlayers, setMaxPlayers] = useState(8);
  const [totalRounds, setTotalRounds] = useState(3);
  const [letterMode, setLetterMode] = useState<'random' | 'manual'>('random');
  const [categories, setCategories] = useState<string[]>(DEFAULT_CATEGORIES);
  const [newCat, setNewCat] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const addCategory = () => {
    const v = newCat.trim();
    if (!v) return;
    if (categories.some((c) => c.toLowerCase() === v.toLowerCase())) {
      setErr('Esa categoría ya está');
      return;
    }
    setCategories([...categories, v]);
    setNewCat('');
    setErr(null);
  };
  const removeCategory = (i: number) => setCategories(categories.filter((_, idx) => idx !== i));
  const moveCategory = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= categories.length) return;
    const next = [...categories];
    [next[i], next[j]] = [next[j], next[i]];
    setCategories(next);
  };

  const valid = name.trim().length >= 2 && categories.length >= 1;

  const submit = async (ev?: FormEvent) => {
    ev?.preventDefault();
    if (!valid || busy) return;
    setBusy(true); setErr(null);
    try {
      const room = await tuttiApi.create({
        name: name.trim(),
        max_players: maxPlayers,
        total_rounds: totalRounds,
        letter_mode: letterMode,
        categories,
        visibility: 'public',
      });
      nav(`/games/tutti-frutti/rooms/${room.id}`);
    } catch (e) {
      if (e instanceof ApiException) setErr(e.message);
      else setErr('Error al crear la sala');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="screen">
      <div className="topbar">
        <button type="button" className="icon-btn" onClick={() => nav(-1)}>
          <Icon name="back" size={20} />
        </button>
        <div className="title">Nueva sala — Tutti Frutti</div>
      </div>

      <form className="scroll pad" onSubmit={submit} style={{ paddingTop: 8 }}>
        <div className="stack" style={{ gap: 16 }}>
          <div className="field">
            <label>Nombre de la sala</label>
            <input className="input" value={name} onChange={(e) => setName(e.target.value)}
              maxLength={80} placeholder="Ej: La causa los viernes" required />
          </div>

          <div className="row" style={{ display: 'flex', gap: 12 }}>
            <div className="field" style={{ flex: 1 }}>
              <label>Jugadores máximos</label>
              <Stepper value={maxPlayers} min={3} max={25} onChange={setMaxPlayers} />
            </div>
            <div className="field" style={{ flex: 1 }}>
              <label>Rondas</label>
              <Stepper value={totalRounds} min={1} max={10} onChange={setTotalRounds} />
            </div>
          </div>

          {/* Modo letra */}
          <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
            <div style={{ padding: '15px 16px' }}>
              <div style={{ fontWeight: 700 }}>¿Cómo se elige la letra?</div>
              <div className="dim" style={{ fontSize: '.82em' }}>
                Letra de cada ronda
              </div>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', borderTop: '1px solid var(--border)' }}>
              <button type="button"
                onClick={() => setLetterMode('random')}
                className={'letter-mode-btn' + (letterMode === 'random' ? ' on' : '')}>
                <Icon name="dice" size={20} color={letterMode === 'random' ? 'var(--accent)' : 'var(--text-faint)'} />
                <div>
                  <div style={{ fontWeight: 700 }}>Aleatoria</div>
                  <div className="dim" style={{ fontSize: '.76em' }}>La app elige (recomendado)</div>
                </div>
              </button>
              <button type="button"
                onClick={() => setLetterMode('manual')}
                className={'letter-mode-btn' + (letterMode === 'manual' ? ' on' : '')}>
                <Icon name="bulb" size={20} color={letterMode === 'manual' ? 'var(--accent)' : 'var(--text-faint)'} />
                <div>
                  <div style={{ fontWeight: 700 }}>Yo elijo</div>
                  <div className="dim" style={{ fontSize: '.76em' }}>Admin la tipea</div>
                </div>
              </button>
            </div>
          </div>

          {/* Categorías */}
          <div className="card" style={{ padding: 16 }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <div>
                <div style={{ fontWeight: 700 }}>Categorías</div>
                <div className="dim" style={{ fontSize: '.78em' }}>
                  Arrástralas mentalmente — usá las flechitas para ordenar
                </div>
              </div>
              <span className="chip">{categories.length}</span>
            </div>

            <div className="stack" style={{ gap: 6, marginTop: 12 }}>
              {categories.map((c, i) => (
                <div key={`${c}-${i}`} className="cat-row">
                  <div className="cat-num">{i + 1}</div>
                  <div className="cat-name">{c}</div>
                  <div className="cat-actions">
                    <button type="button" onClick={() => moveCategory(i, -1)} disabled={i === 0}
                      className="icon-btn-sm" title="Subir">↑</button>
                    <button type="button" onClick={() => moveCategory(i, 1)} disabled={i === categories.length - 1}
                      className="icon-btn-sm" title="Bajar">↓</button>
                    <button type="button" onClick={() => removeCategory(i)}
                      className="icon-btn-sm danger" title="Eliminar">
                      <Icon name="close" size={14} color="currentColor" />
                    </button>
                  </div>
                </div>
              ))}
            </div>

            <div className="add-cat" style={{ marginTop: 12 }}>
              <input className="input" value={newCat}
                onChange={(e) => setNewCat(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addCategory(); } }}
                placeholder="Nueva categoría (ej: Animal, Comida…)" maxLength={50} />
              <button type="button" className="btn ghost" onClick={addCategory} disabled={!newCat.trim()}>
                <Icon name="plus" size={16} color="var(--text)" />
                Agregar
              </button>
            </div>
          </div>

          {err && <div className="error fade-up">{err}</div>}
        </div>
      </form>

      <div className="pad" style={{ borderTop: '1px solid var(--border)', background: 'var(--bg-1)' }}>
        <button className="btn" onClick={() => void submit()} disabled={!valid || busy}>
          {busy ? 'Creando…' : 'Crear sala'}
          {!busy && <Icon name="arrow" size={18} color="#fff" />}
        </button>
      </div>

      <style>{`
        .letter-mode-btn {
          display:flex; align-items:center; gap:10px; padding:14px 16px;
          background:transparent; border:0; color:var(--text); font:inherit;
          cursor:pointer; text-align:left;
        }
        .letter-mode-btn + .letter-mode-btn { border-left:1px solid var(--border); }
        .letter-mode-btn:hover { background:color-mix(in oklab, var(--surface-2) 40%, transparent); }
        .letter-mode-btn.on {
          background:color-mix(in oklab, var(--accent) 14%, transparent);
          color:var(--text);
        }
        .cat-row {
          display:flex; align-items:center; gap:10px; padding:8px 12px;
          background:var(--surface-2); border:1px solid var(--border); border-radius:10px;
        }
        .cat-num {
          width:24px; height:24px; border-radius:8px;
          background:var(--surface-3); display:grid; place-items:center;
          font-weight:700; font-size:.74em; color:var(--text-faint);
        }
        .cat-name { flex:1; font-weight:600; }
        .cat-actions { display:flex; gap:4px; align-items:center; }
        .icon-btn-sm {
          width:28px; height:28px; border-radius:8px;
          display:grid; place-items:center;
          background:var(--surface-3); border:1px solid var(--border);
          color:var(--text-dim); cursor:pointer; font-size:.85em; font-weight:700;
        }
        .icon-btn-sm:hover:not(:disabled) { color:var(--text); border-color:var(--accent); }
        .icon-btn-sm:disabled { opacity:.4; cursor:not-allowed; }
        .icon-btn-sm.danger:hover { color:var(--bad); border-color:var(--bad); }
        .add-cat { display:flex; gap:8px; }
        .add-cat .input { flex:1; }
        .add-cat .btn { width:auto; padding:0 14px; flex:none; }
      `}</style>
    </div>
  );
}

function Stepper({ value, onChange, min, max }: {
  value: number; onChange: (v: number) => void; min: number; max: number;
}) {
  return (
    <div className="stepper" style={{
      display: 'flex', alignItems: 'center', gap: 8,
      background: 'var(--surface-2)', border: '1px solid var(--border)',
      borderRadius: 10, padding: '4px 6px',
    }}>
      <button type="button" onClick={() => onChange(Math.max(min, value - 1))}
        disabled={value <= min}
        style={{ width: 32, height: 32, borderRadius: 8, border: 0, background: 'var(--surface-3)', cursor: 'pointer', fontWeight: 700 }}>−</button>
      <div style={{ flex: 1, textAlign: 'center', fontFamily: 'var(--font-display)', fontWeight: 700, fontSize: '1.1em' }}>{value}</div>
      <button type="button" onClick={() => onChange(Math.min(max, value + 1))}
        disabled={value >= max}
        style={{ width: 32, height: 32, borderRadius: 8, border: 0, background: 'var(--surface-3)', cursor: 'pointer', fontWeight: 700 }}>+</button>
    </div>
  );
}
