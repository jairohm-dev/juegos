import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { me as meApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { ApiException } from '@/api/client';
import { Avatar, AVATAR_BGS, AVATAR_COLORS, CHARACTERS, Icon } from '@/components/Avatar';
import { GAMES } from '@/games/catalog';
import type { UserStatsResponse, ImpostorStats } from '@/api/types';

interface Device {
  id: string;
  platform: string;
  device_name: string;
  ip_address: string;
  location_label: string;
  first_seen_at: string;
  last_seen_at: string;
  revoked_at?: string;
}

export function ProfilePage() {
  const nav = useNavigate();
  const user = useAuthStore((s) => s.user);
  const setUser = useAuthStore((s) => s.setUser);

  // Estado local del form. Se hidrata cuando user llega del servidor.
  const [name, setName]   = useState('');
  const [char, setChar]   = useState<string>('blob');
  const [bg, setBg]       = useState<string>(AVATAR_BGS[0]);
  const [color, setColor] = useState<string>('#ffffff');
  const [hydrated, setHydrated] = useState(false);

  const [devices, setDevices] = useState<Device[]>([]);
  const [stats, setStats] = useState<UserStatsResponse | null>(null);
  const [selectedGame, setSelectedGame] = useState<string>('impostor');
  const [err, setErr] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [savedAt, setSavedAt] = useState<number | null>(null);

  // Hidrata el form la primera vez que el user esté disponible o cambie de identidad.
  useEffect(() => {
    if (user && !hydrated) {
      setName(user.name);
      setChar(user.avatar_char || 'blob');
      setBg(user.avatar_bg || AVATAR_BGS[0]);
      setColor(user.avatar_color || '#ffffff');
      setHydrated(true);
    }
  }, [user, hydrated]);

  useEffect(() => {
    meApi.devices().then((d) => setDevices(d as Device[])).catch(() => {});
    meApi.stats().then(setStats).catch(() => {});
  }, []);

  // ¿Hay cambios sin guardar?
  const dirty = useMemo(() => {
    if (!user || !hydrated) return false;
    return (
      name !== user.name ||
      char !== (user.avatar_char || 'blob') ||
      bg   !== (user.avatar_bg   || AVATAR_BGS[0]) ||
      color !== (user.avatar_color || '#ffffff')
    );
  }, [user, hydrated, name, char, bg, color]);

  const save = async () => {
    setErr(null);
    setFieldErrors({});
    try {
      const u = await meApi.update({
        name,
        avatar_char: char,
        avatar_bg: bg,
        avatar_color: color,
      } as any);
      setUser(u);
      setSavedAt(Date.now());
    } catch (e) {
      if (e instanceof ApiException) {
        setErr(e.message);
        if (e.fields) setFieldErrors(e.fields);
      } else {
        setErr('Error al guardar');
      }
    }
  };

  const revoke = async (id: string) => {
    try {
      await meApi.revokeDev(id);
      setDevices((ds) => ds.map((d) => (d.id === id ? { ...d, revoked_at: new Date().toISOString() } : d)));
    } catch (e) {
      setErr(e instanceof ApiException ? e.message : 'No se pudo revocar');
    }
  };

  if (!user) {
    return (
      <div className="screen pad" style={{ justifyContent: 'center', textAlign: 'center' }}>
        <p className="dim">Cargando…</p>
      </div>
    );
  }

  const showJustSaved = savedAt !== null && Date.now() - savedAt < 2400;

  return (
    <div className="screen">
      <div className="topbar">
        <button className="icon-btn" onClick={() => nav('/')}><Icon name="back" size={20} /></button>
        <div className="title">Tu perfil</div>
        {showJustSaved && (
          <span className="chip on">
            <Icon name="check" size={13} color="var(--ok)" stroke={3} /> Guardado
          </span>
        )}
      </div>

      <div className="scroll pad" style={{ paddingTop: 8 }}>
        <div className="fade-up stack" style={{ alignItems: 'center', gap: 14, marginBottom: 20 }}>
          <Avatar char={char} color={color} bg={bg} size={92} name={name} />
          <div className="chip"><Icon name="bulb" size={14} color="var(--accent)" /> Personaliza tu personaje</div>
        </div>

        <div className="stack" style={{ gap: 16 }}>
          <div className="field">
            <label>Personaje</label>
            <div style={{ display: 'flex', gap: 10, overflowX: 'auto', paddingBottom: 4 }}>
              {CHARACTERS.map((c) => (
                <button
                  type="button" key={c} onClick={() => setChar(c)}
                  style={{
                    flex: 'none', borderRadius: 14, padding: 5,
                    background: char === c ? 'var(--surface-3)' : 'var(--surface-2)',
                    border: `1.5px solid ${char === c ? 'var(--accent)' : 'var(--border)'}`,
                    cursor: 'pointer',
                  }}
                >
                  <Avatar char={c} color={color} bg={bg} size={44} name={c} />
                </button>
              ))}
            </div>
          </div>

          <div className="field">
            <label>Color de fondo</label>
            <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
              {AVATAR_BGS.map((c) => (
                <button
                  type="button" key={c} onClick={() => setBg(c)}
                  style={{
                    width: 34, height: 34, borderRadius: '50%', background: c, flex: 'none', cursor: 'pointer',
                    boxShadow: bg === c ? '0 0 0 2px var(--bg-1), 0 0 0 4px var(--accent)' : 'inset 0 0 0 1px #ffffff22',
                  }}
                />
              ))}
            </div>
          </div>

          <div className="field">
            <label>Color del personaje</label>
            <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
              {AVATAR_COLORS.map((c) => (
                <button
                  type="button" key={c} onClick={() => setColor(c)}
                  style={{
                    width: 34, height: 34, borderRadius: '50%', background: c, flex: 'none', cursor: 'pointer',
                    boxShadow: color === c ? '0 0 0 2px var(--bg-1), 0 0 0 4px var(--accent)' : 'inset 0 0 0 1px #ffffff22',
                  }}
                />
              ))}
            </div>
          </div>

          <div className="field">
            <label>Nombre</label>
            <input className="input" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
          </div>

          <div className="card">
            <div className="dim" style={{ fontSize: '.85em' }}>Cuenta</div>
            <div style={{ fontWeight: 700, marginTop: 4 }}>{user.email}</div>
            <div className="dim" style={{ fontSize: '.82em', marginTop: 2 }}>
              {user.country_code} · {user.balance.toFixed(2)} {user.currency_code}
            </div>
          </div>
        </div>

        {/* Estadísticas por juego */}
        <div className="eyebrow" style={{ display: 'block', margin: '22px 2px 12px' }}>Estadísticas</div>
        <StatsSection
          stats={stats}
          selectedGame={selectedGame}
          onChangeGame={setSelectedGame}
        />

        <div className="eyebrow" style={{ display: 'block', margin: '22px 2px 12px' }}>Dispositivos</div>
        <div className="stack" style={{ gap: 8 }}>
          {devices.length === 0 && <p className="dim">No hay dispositivos registrados.</p>}
          {devices.map((d) => (
            <div key={d.id} className="card" style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
              <div style={{ flex: 1 }}>
                <div style={{ fontWeight: 700 }}>{d.device_name || d.platform}</div>
                <div className="dim" style={{ fontSize: '.78em' }}>
                  {d.platform} · {d.ip_address} {d.location_label && `· ${d.location_label}`}
                </div>
                <div className="dim" style={{ fontSize: '.78em' }}>
                  Último uso: {new Date(d.last_seen_at).toLocaleString()}
                </div>
              </div>
              {d.revoked_at
                ? <span className="chip">revocado</span>
                : <button className="btn sm danger" onClick={() => revoke(d.id)}>Revocar</button>}
            </div>
          ))}
        </div>

        {err && (
          <div className="error fade-up" style={{ marginTop: 14 }}>
            {err}
            {Object.keys(fieldErrors).length > 0 && (
              <ul style={{ margin: '6px 0 0 18px', padding: 0, fontSize: '.85em' }}>
                {Object.entries(fieldErrors).map(([f, v]) => (
                  <li key={f}><b>{f}</b>: {v}</li>
                ))}
              </ul>
            )}
          </div>
        )}
        <div style={{ height: 14 }} />
      </div>

      <div className="pad" style={{ borderTop: '1px solid var(--border)', background: 'var(--bg-1)' }}>
        <button className="btn" onClick={save} disabled={!dirty}>
          {showJustSaved ? (
            <><Icon name="check" size={18} color="#fff" stroke={3} /> Guardado</>
          ) : dirty ? 'Guardar cambios' : 'Sin cambios'}
        </button>
      </div>

      {showJustSaved && <div className="toast">Perfil actualizado</div>}
    </div>
  );
}

// ============================================================================
// StatsSection — selector de juego + cards con métricas all-time.
//
// Sólo "Impostor" tiene datos hoy. Los demás juegos del catálogo aparecen
// como opción deshabilitada con label "Próximamente" para que el usuario vea
// hacia dónde crece la plataforma.
// ============================================================================

const LEVEL_META: Record<string, { label: string; color: string; bg: string }> = {
  novato:     { label: 'Novato',     color: '#94a3b8', bg: 'rgba(148,163,184,0.16)' },
  aprendiz:   { label: 'Aprendiz',   color: '#22d3a8', bg: 'rgba(34,211,168,0.18)'   },
  intermedio: { label: 'Intermedio', color: '#3b9eff', bg: 'rgba(59,158,255,0.18)'   },
  experto:    { label: 'Experto',    color: '#a78bfa', bg: 'rgba(167,139,250,0.20)'  },
  leyenda:    { label: 'Leyenda',    color: '#fbbf24', bg: 'rgba(251,191,36,0.20)'   },
};

function StatsSection({
  stats, selectedGame, onChangeGame,
}: {
  stats: UserStatsResponse | null;
  selectedGame: string;
  onChangeGame: (id: string) => void;
}) {
  const game = GAMES.find((g) => g.id === selectedGame);
  return (
    <div className="stack" style={{ gap: 12 }}>
      {/* Selector de juego */}
      <div className="field">
        <label>Juego</label>
        <select
          className="input"
          value={selectedGame}
          onChange={(e) => onChangeGame(e.target.value)}
          style={{ cursor: 'pointer' }}
        >
          {GAMES.map((g) => (
            <option key={g.id} value={g.id} disabled={!g.available}>
              {g.name}{!g.available ? ' (próximamente)' : ''}
            </option>
          ))}
        </select>
      </div>

      {/* Stats del juego seleccionado */}
      {selectedGame === 'impostor' && (
        <ImpostorStatsCards stats={stats?.games.impostor ?? null} accent={game?.accent ?? '#22d3a8'} />
      )}

      {/* Placeholder para juegos no implementados */}
      {selectedGame !== 'impostor' && (
        <div className="card" style={{
          padding: 18, textAlign: 'center',
          background: 'color-mix(in oklab, var(--surface-2) 60%, transparent)',
        }}>
          <Icon name="bulb" size={24} color="var(--accent)" />
          <div style={{ fontWeight: 700, marginTop: 8 }}>{game?.name ?? 'Juego'} — próximamente</div>
          <div className="dim" style={{ fontSize: '.85em', marginTop: 4 }}>
            Cuando esté disponible, aquí verás tus estadísticas.
          </div>
        </div>
      )}
    </div>
  );
}

function ImpostorStatsCards({ stats, accent }: { stats: ImpostorStats | null; accent: string }) {
  if (!stats || stats.rounds_played === 0) {
    const lvl = LEVEL_META.novato;
    return (
      <div className="card" style={{ padding: 18, textAlign: 'center' }}>
        <div className="ps-level" style={{ color: lvl.color, background: lvl.bg }}>{lvl.label}</div>
        <div style={{ fontWeight: 700, marginTop: 12 }}>Aún no has jugado</div>
        <div className="dim" style={{ fontSize: '.85em', marginTop: 4 }}>
          Únete a una sala y juega tu primera ronda para ver tus stats.
        </div>
        <style>{psStylesheet(accent)}</style>
      </div>
    );
  }
  const lvl = LEVEL_META[stats.level] ?? LEVEL_META.novato;
  const winPct  = (stats.win_rate * 100).toFixed(0);
  const liarPct = (stats.liar_rate * 100).toFixed(0);
  return (
    <div className="stack" style={{ gap: 12 }}>
      {/* Card "nivel" grande */}
      <div className="card" style={{ padding: 18 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <div>
            <div className="dim" style={{ fontSize: '.78em' }}>NIVEL ACTUAL</div>
            <div className="ps-level-big" style={{ color: lvl.color }}>{lvl.label}</div>
            <div className="dim" style={{ fontSize: '.78em', marginTop: 2 }}>
              {stats.rounds_played} ronda{stats.rounds_played === 1 ? '' : 's'} jugada{stats.rounds_played === 1 ? '' : 's'}
            </div>
          </div>
          <div className="ps-level-badge" style={{ color: lvl.color, background: lvl.bg }}>
            <Icon name="crown" size={28} color={lvl.color} />
          </div>
        </div>
      </div>

      {/* Grid de métricas */}
      <div className="ps-grid">
        <div className="card ps-cell">
          <div className="dim ps-cell-label">VICTORIAS</div>
          <div className="ps-cell-big">{stats.total_wins}</div>
          <div className="dim ps-cell-sub">{winPct}% de win-rate</div>
        </div>
        <div className="card ps-cell">
          <div className="dim ps-cell-label">FUISTE IMPOSTOR</div>
          <div className="ps-cell-big">{stats.times_impostor}</div>
          <div className="dim ps-cell-sub">{stats.impostor_wins} ganadas</div>
        </div>
        <div className="card ps-cell">
          <div className="dim ps-cell-label">LE SABES A MENTIR</div>
          <div className="ps-cell-big">{liarPct}<span className="ps-cell-pct">%</span></div>
          <div className="dim ps-cell-sub">como impostor</div>
        </div>
        <div className="card ps-cell">
          <div className="dim ps-cell-label">CON LA TRIPULACIÓN</div>
          <div className="ps-cell-big">{stats.crew_wins}</div>
          <div className="dim ps-cell-sub">de {stats.rounds_played - stats.times_impostor} rondas</div>
        </div>
      </div>

      {(stats.first_played_at || stats.last_played_at) && (
        <div className="dim ps-since">
          {stats.first_played_at && (
            <span>Jugando desde {new Date(stats.first_played_at).toLocaleDateString()}</span>
          )}
          {stats.last_played_at && (
            <span> · Última partida: {new Date(stats.last_played_at).toLocaleDateString()}</span>
          )}
        </div>
      )}

      <style>{psStylesheet(accent)}</style>
    </div>
  );
}

function psStylesheet(accent: string) {
  return `
    .ps-level {
      display:inline-flex; align-items:center;
      padding:4px 10px; border-radius:999px;
      font-size:.74em; font-weight:700; letter-spacing:.06em;
    }
    .ps-level-big {
      font-family:var(--font-display); font-weight:800;
      font-size:1.85em; letter-spacing:-.01em;
      margin-top:2px;
    }
    .ps-level-badge {
      width:56px; height:56px; border-radius:18px;
      display:grid; place-items:center; flex:none;
    }
    .ps-grid {
      display:grid; gap:10px;
      grid-template-columns:repeat(2, 1fr);
    }
    .ps-cell { padding:14px; }
    .ps-cell-label {
      font-size:.66em; font-weight:700; letter-spacing:.14em;
      color:var(--text-faint);
    }
    .ps-cell-big {
      font-family:var(--font-display); font-weight:800;
      font-size:1.8em; line-height:1;
      margin-top:6px;
      color: ${accent};
    }
    .ps-cell-pct {
      font-size:.6em; color:var(--text-dim); margin-left:2px;
    }
    .ps-cell-sub {
      font-size:.74em; margin-top:4px;
    }
    .ps-since {
      font-size:.78em; padding:0 4px;
      text-align:center;
    }
  `;
}
