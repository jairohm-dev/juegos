import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { Avatar, Icon } from '@/components/Avatar';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { PullToRefresh } from '@/components/PullToRefresh';
import { PinPromptModal } from '@/components/PinPromptModal';

/**
 * GameHomeShell — landing page de UN juego. La estructura (topbar, acciones,
 * lista de salas con tabs públicas/privadas, modal de PIN, logout) es la
 * misma para todos los juegos; sólo cambian:
 *   - el nombre/accent del juego
 *   - los hrefs (crear / catálogo)
 *   - cómo se renderizan los pills de cada sala (cada juego tiene sus campos)
 *   - el callback `onEnter(room, opts?)` que sabe pegarle a la API correcta
 *
 * El shell se queda con la UI común (tabs, modal de PIN, pull-to-refresh,
 * estado de logout) — el wrapper (HomePage / TuttiHomePage) sólo le pasa
 * data + handlers.
 */
export interface GameRoomPill {
  /** Nombre de ícono de @/components/Avatar `<Icon>`. */
  icon: 'users' | 'eye' | 'bulb' | 'crown' | 'lock' | 'sparkles';
  text: string | number;
  tone?: 'default' | 'live' | 'bet' | 'cat';
  title?: string;
}

export interface GameRoomCardData {
  id: string;
  code: string;
  name: string;
  visibility: 'public' | 'private';
  private_mode?: 'pin' | 'approval' | null;
  isLive: boolean;
  owner?: {
    id: string;
    name: string;
    avatar_char: string;
    avatar_color: string;
    avatar_bg: string;
  };
  pills: GameRoomPill[];
  /** Capacidad — sólo se usa para el "/N" del primer pill si quieres. Si el
   *  wrapper ya mete ese dato en pills, déjalo undefined. */
  membersCountLabel?: string;
}

export interface GameHomeUser {
  id: string;
  name: string;
  avatar_char: string;
  avatar_color: string;
  avatar_bg: string;
  balance?: number;
  currency_code?: string;
}

export interface GameHomeShellProps {
  gameName: string;
  accent: string;
  /** Color del avatar/wrapper del card "Crear sala". Por defecto = accent. */
  createIconColor?: string;
  catalogHref: string;
  createHref: string;
  joinHref: string;
  user: GameHomeUser;
  rooms: GameRoomCardData[];

  /** Texto auxiliar de los dos cards de acción. */
  createSub?: string;
  joinSub?: string;

  /** Si se pasa, aparece botón de logout arriba a la derecha. */
  onLogout?: () => void | Promise<void>;

  /** Pull-to-refresh (refetch manual). */
  onRefresh?: () => Promise<void>;

  /** Click en una sala. Si `pin` viene, es desde el PinPromptModal: el
   *  callback debe TIRAR si el PIN es inválido. Si no viene, es click directo
   *  (públicas o privadas modo "approval"). */
  onEnter: (room: GameRoomCardData, opts: { pin?: string }) => Promise<void>;

  /** Texto del CTA del estado vacío y del subtítulo. */
  emptyTitlePublic?: string;
  emptyTitlePrivate?: string;
  emptySubPublic?: string;
  emptySubPrivate?: string;

  /** Mostrar el saldo del usuario en el topbar. Impostor sí, Tutti no. */
  showBalance?: boolean;
}

export function GameHomeShell(props: GameHomeShellProps) {
  const {
    gameName, accent, createIconColor, catalogHref, createHref, joinHref,
    user, rooms, createSub, joinSub, onLogout, onRefresh, onEnter,
    emptyTitlePublic = 'Aún no hay salas públicas',
    emptyTitlePrivate = 'No hay salas privadas activas',
    emptySubPublic = 'Sé el primero — crea una sala y comparte el enlace.',
    emptySubPrivate = 'Las privadas tienen PIN o aprobación. Si te invitaron, usa el código.',
    showBalance = false,
  } = props;

  const [askLogout, setAskLogout] = useState(false);
  const [tab, setTab] = useState<'public' | 'private'>('public');
  const [pinFor, setPinFor] = useState<GameRoomCardData | null>(null);

  const publicRooms = useMemo(() => rooms.filter((r) => r.visibility === 'public'), [rooms]);
  const privateRooms = useMemo(() => rooms.filter((r) => r.visibility === 'private'), [rooms]);
  const listed = tab === 'public' ? publicRooms : privateRooms;

  const handleClick = (r: GameRoomCardData) => {
    if (r.visibility === 'private' && r.private_mode === 'pin') {
      setPinFor(r);
      return;
    }
    void onEnter(r, {});
  };

  const submitPin = async (pin: string) => {
    if (!pinFor) return;
    await onEnter(pinFor, { pin });
    setPinFor(null);
  };

  const iconWrap = (color: string): React.CSSProperties => ({
    width: 50, height: 50, borderRadius: 14, flex: 'none', display: 'grid', placeItems: 'center',
    background: `linear-gradient(140deg, ${color}, color-mix(in oklab, ${color} 55%, #000))`,
    boxShadow: `0 8px 20px -8px ${color}`,
  });

  return (
    <div className="screen home-screen" style={{ ['--game-accent' as any]: accent }}>
      <header className="home-topbar fade-up">
        <div className="home-topbar-left">
          <Link to={catalogHref} className="icon-btn" aria-label="Volver al catálogo">
            <Icon name="back" size={18} />
          </Link>
          <div className="home-topbar-title">
            <div className="eyebrow" style={{ fontSize: '.7em' }}>JUEGO</div>
            <div style={{ fontWeight: 700, fontFamily: 'var(--font-display)' }}>{gameName}</div>
          </div>
        </div>
        <Link to="/profile" className="home-greet" title="Editar perfil">
          <Avatar char={user.avatar_char} color={user.avatar_color} bg={user.avatar_bg} size={48} name={user.name} />
          <div className="home-greet-text">
            <div className="dim home-hello">{user.name}</div>
            {showBalance && user.balance !== undefined && (
              <div className="dim home-balance">{user.balance.toFixed(2)} {user.currency_code}</div>
            )}
          </div>
        </Link>
        {onLogout && (
          <div className="home-topbar-actions">
            <button className="icon-btn home-logout-btn" onClick={() => setAskLogout(true)}
              title="Cerrar sesión" aria-label="Cerrar sesión">
              <Icon name="logout" size={18} />
            </button>
          </div>
        )}
      </header>

      <PullToRefresh
        onRefresh={onRefresh ?? (async () => {})}
        className="home-body"
        disabled={askLogout || !!pinFor || !onRefresh}
      >
        <div className="home-content">
          <div className="eyebrow fade-up d1 home-section-label">¿Qué hacemos?</div>
          <div className="home-action-grid fade-up d2">
            <Link to={createHref} className="home-action-card">
              <div className="home-action-icon" style={iconWrap(createIconColor ?? accent)}>
                <Icon name="crown" size={26} color="#fff" />
              </div>
              <div className="home-action-text">
                <div className="home-action-title">Crear sala</div>
                {createSub && <div className="dim home-action-sub">{createSub}</div>}
              </div>
              <Icon name="arrow" size={20} color="var(--text-faint)" />
            </Link>

            <Link to={joinHref} className="home-action-card">
              <div className="home-action-icon" style={iconWrap('#3b9eff')}>
                <Icon name="users" size={26} color="#fff" />
              </div>
              <div className="home-action-text">
                <div className="home-action-title">Unirse a sala</div>
                {joinSub && <div className="dim home-action-sub">{joinSub}</div>}
              </div>
              <Icon name="arrow" size={20} color="var(--text-faint)" />
            </Link>
          </div>

          {/* Tabs Públicas / Privadas (mismo flujo para todos los juegos) */}
          <div className="fade-up d3 gh-tabs-row">
            <button type="button"
              className={'gh-tab-btn' + (tab === 'public' ? ' active' : '')}
              onClick={() => setTab('public')}>
              Públicas <span className="gh-tab-count">{publicRooms.length}</span>
            </button>
            <button type="button"
              className={'gh-tab-btn' + (tab === 'private' ? ' active' : '')}
              onClick={() => setTab('private')}>
              Privadas <span className="gh-tab-count">{privateRooms.length}</span>
            </button>
          </div>

          {listed.length === 0 ? (
            <div className="home-empty fade-up d4">
              <Icon name={tab === 'private' ? 'lock' : 'sparkles'} size={28} color="var(--text-faint)" />
              <div className="home-empty-title">
                {tab === 'private' ? emptyTitlePrivate : emptyTitlePublic}
              </div>
              <div className="dim home-empty-sub">
                {tab === 'private' ? emptySubPrivate : emptySubPublic}
              </div>
              <Link to={createHref} className="btn home-empty-cta">Crear sala</Link>
            </div>
          ) : (
            <div className="home-rooms-grid fade-up d4">
              {listed.map((r) => (
                <button key={r.id} type="button"
                  onClick={() => handleClick(r)}
                  className="home-room-card">
                  <div className="home-room-top">
                    <div className="home-room-title-wrap">
                      <div className="home-room-name">{r.name}</div>
                      {r.owner && (
                        <div className="home-room-owner">
                          <Avatar char={r.owner.avatar_char} color={r.owner.avatar_color}
                            bg={r.owner.avatar_bg} size={20} name={r.owner.name} />
                          <span className="dim">por</span>
                          <span className="home-room-owner-name">
                            {r.owner.id === user.id ? 'Tú' : r.owner.name}
                          </span>
                        </div>
                      )}
                    </div>
                    {r.visibility === 'private'
                      ? <span className="gh-pill-private">
                          <Icon name="lock" size={12} color={accent} />
                          {r.private_mode === 'pin' ? 'PIN' : 'Aprobación'}
                        </span>
                      : <span className="chip home-room-code">{r.code}</span>}
                  </div>
                  <div className="home-room-meta">
                    {r.pills.map((p, i) => (
                      <span key={i} className={
                        'home-room-pill'
                        + (p.tone === 'live' ? ' home-room-pill-live' : '')
                        + (p.tone === 'bet'  ? ' home-room-pill-bet'  : '')
                        + (p.tone === 'cat'  ? ' home-room-pill-cat'  : '')
                      } title={p.title}>
                        <Icon name={p.icon} size={13} color="currentColor" stroke={2.2} />
                        {p.text}
                      </span>
                    ))}
                    {r.isLive && (
                      <span className="home-room-pill home-room-pill-live">en vivo</span>
                    )}
                  </div>
                </button>
              ))}
            </div>
          )}
        </div>
      </PullToRefresh>

      <PinPromptModal
        open={!!pinFor}
        accent={accent}
        roomName={pinFor?.name ?? ''}
        onSubmit={submitPin}
        onCancel={() => setPinFor(null)}
      />

      {onLogout && (
        <ConfirmDialog
          open={askLogout}
          variant="danger"
          title="¿Cerrar sesión?"
          message="Tendrás que iniciar sesión otra vez para volver a jugar."
          confirmLabel="Cerrar sesión"
          cancelLabel="Cancelar"
          onConfirm={async () => { setAskLogout(false); await onLogout(); }}
          onCancel={() => setAskLogout(false)}
        />
      )}

      <style>{`
        .home-screen { display:flex; flex-direction:column; height:100%; }

        .home-topbar {
          flex:none; display:flex; align-items:center; justify-content:space-between;
          gap:14px; padding:18px clamp(16px, 4vw, 32px);
          border-bottom:1px solid var(--border);
          background:linear-gradient(180deg,
            color-mix(in oklab, var(--surface-1) 90%, transparent), transparent);
        }
        .home-topbar-left { display:flex; align-items:center; gap:12px; min-width:0; }
        .home-topbar-title { line-height:1.1; display:flex; flex-direction:column; }
        .home-topbar-actions { display:flex; gap:8px; align-items:center; }
        .home-greet {
          display:flex; align-items:center; gap:14px;
          text-decoration:none; color:inherit;
          padding:6px 10px 6px 6px; border-radius:16px;
          transition:background .15s ease; min-width:0;
        }
        .home-greet:hover { background:color-mix(in oklab, var(--surface-1) 50%, transparent); }
        .home-hello   { font-size:.78em; }
        .home-balance { font-size:.76em; }
        .home-logout-btn { color:var(--text-dim);
          transition:color .15s ease, background .15s ease, border-color .15s ease; }
        .home-logout-btn:hover {
          color:var(--bad); border-color:color-mix(in oklab, var(--bad) 50%, var(--border));
          background:color-mix(in oklab, var(--bad) 12%, transparent);
        }

        .home-body { flex:1; min-height:0; }
        .home-content { width:100%; max-width:1100px; margin:0 auto;
          padding:clamp(20px, 4vw, 36px) clamp(16px, 4vw, 32px) 40px; }

        .home-section-label { display:block; margin-bottom:14px; }
        .home-action-grid { display:grid; gap:12px; grid-template-columns:1fr; margin-bottom:8px; }
        @media (min-width: 760px) { .home-action-grid { grid-template-columns:repeat(2, 1fr); } }

        .home-action-card {
          display:flex; align-items:center; gap:14px; padding:16px;
          background:var(--surface-1); border:1px solid var(--border);
          border-radius:var(--radius); text-decoration:none; color:var(--text);
          transition:transform .12s ease, background .15s ease, border-color .15s ease;
          min-height:84px;
        }
        .home-action-card:hover {
          transform:translateY(-1px);
          background:color-mix(in oklab, var(--surface-1) 85%, var(--game-accent) 8%);
          border-color:color-mix(in oklab, var(--game-accent) 30%, var(--border));
        }
        .home-action-text { flex:1; min-width:0; }
        .home-action-title { font-family:var(--font-display); font-weight:700; font-size:1.05em; }
        .home-action-sub  { font-size:.82em; margin-top:2px; }

        .gh-tabs-row {
          display:flex; gap:8px; margin:24px 0 14px; padding-bottom:2px;
          border-bottom:1px solid var(--border);
        }
        .gh-tab-btn {
          background:transparent; border:none; color:var(--text-dim);
          padding:10px 14px 12px; font:inherit; font-weight:700; cursor:pointer;
          border-bottom:2px solid transparent; margin-bottom:-1px;
          display:inline-flex; align-items:center; gap:8px;
          transition:color .15s ease, border-color .15s ease;
        }
        .gh-tab-btn:hover { color:var(--text); }
        .gh-tab-btn.active { color:var(--game-accent); border-color:var(--game-accent); }
        .gh-tab-count {
          font-size:.75em; font-weight:700; padding:2px 8px; border-radius:999px;
          background:color-mix(in oklab, var(--surface-2) 70%, transparent);
          color:var(--text-dim);
        }
        .gh-tab-btn.active .gh-tab-count {
          background:color-mix(in oklab, var(--game-accent) 22%, transparent);
          color:var(--game-accent);
        }
        .gh-pill-private {
          display:inline-flex; align-items:center; gap:5px;
          padding:3px 9px; border-radius:999px; font-size:.72em; font-weight:600;
          color:var(--game-accent);
          background:color-mix(in oklab, var(--game-accent) 14%, transparent);
          border:1px solid color-mix(in oklab, var(--game-accent) 35%, var(--border));
          flex:none;
        }

        .home-rooms-grid { display:grid; gap:12px; grid-template-columns:1fr; }
        @media (min-width: 640px)  { .home-rooms-grid { grid-template-columns:repeat(2, 1fr); } }
        @media (min-width: 1024px) { .home-rooms-grid { grid-template-columns:repeat(3, 1fr); } }

        .home-room-card {
          display:flex; flex-direction:column; gap:10px;
          padding:14px 16px; background:var(--surface-1);
          border:1px solid var(--border); border-radius:var(--radius);
          text-decoration:none; color:var(--text);
          transition:transform .12s ease, background .15s ease, border-color .15s ease;
          text-align:left; font:inherit; cursor:pointer; width:100%;
        }
        .home-room-card:focus-visible {
          outline:2px solid color-mix(in oklab, var(--game-accent) 60%, transparent);
          outline-offset:2px;
        }
        .home-room-card:hover {
          transform:translateY(-1px);
          background:color-mix(in oklab, var(--surface-1) 80%, var(--game-accent) 10%);
          border-color:color-mix(in oklab, var(--game-accent) 35%, var(--border));
        }
        .home-room-top {
          display:flex; justify-content:space-between; align-items:flex-start; gap:10px;
        }
        .home-room-title-wrap { display:flex; flex-direction:column; gap:4px; min-width:0; flex:1; }
        .home-room-name {
          font-family:var(--font-display); font-weight:700;
          color:var(--game-accent); font-size:1.05em;
          min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap;
        }
        .home-room-owner {
          display:flex; align-items:center; gap:6px;
          font-size:.78em; color:var(--text-dim); min-width:0;
        }
        .home-room-owner-name {
          color:var(--text); font-weight:600;
          overflow:hidden; text-overflow:ellipsis; white-space:nowrap;
        }
        .home-room-code {
          flex:none; letter-spacing:.14em; font-weight:700; font-size:.72em;
          align-self:flex-start;
        }
        .home-room-meta { display:flex; flex-wrap:wrap; gap:6px; }
        .home-room-pill {
          display:inline-flex; align-items:center; gap:5px;
          padding:3px 9px; border-radius:999px;
          background:color-mix(in oklab, var(--surface-2) 60%, transparent);
          border:1px solid var(--border);
          font-size:.72em; color:var(--text-dim);
        }
        .home-room-pill-bet {
          color:#fbbf24;
          border-color:color-mix(in oklab, #fbbf24 35%, var(--border));
          background:color-mix(in oklab, #fbbf24 10%, transparent);
        }
        .home-room-pill-cat {
          color:#22d3a8;
          border-color:color-mix(in oklab, #22d3a8 30%, var(--border));
          background:color-mix(in oklab, #22d3a8 8%, transparent);
          max-width:160px; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;
        }
        .home-room-pill-live {
          color:var(--bad);
          border-color:color-mix(in oklab, var(--bad) 35%, var(--border));
          background:color-mix(in oklab, var(--bad) 10%, transparent);
          letter-spacing:.05em;
        }

        .home-empty {
          display:flex; flex-direction:column; align-items:center; gap:8px;
          padding:32px 24px; background:var(--surface-1);
          border:1px dashed var(--border); border-radius:var(--radius); text-align:center;
        }
        .home-empty-title { font-weight:700; margin-top:4px; }
        .home-empty-sub   { font-size:.85em; max-width:320px; }
        .home-empty-cta   { margin-top:12px; min-width:160px; }
      `}</style>
    </div>
  );
}
