import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuthStore } from '@/state/auth';
import { auth as authApi } from '@/api/endpoints';
import { Avatar, Icon } from '@/components/Avatar';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { GameIntro } from '@/components/GameIntro';
import { GAMES, type GameEntry } from '@/games/catalog';

/**
 * GamesGalleryPage — pantalla principal de Inka Games (post-login).
 *
 * Muestra:
 *   1. Topbar con avatar, saludo, saldo y botón de logout (igual estilo que
 *      la antigua HomePage del Impostor).
 *   2. Catálogo de juegos como cards. Si un juego está `available: false`
 *      se muestra como "Próximamente" — sin link, con icono atenuado.
 *   3. Al click en un juego activo, se muestra `GameIntro` (overlay con
 *      animación) y luego se navega a `/games/<id>`.
 */
export function GamesGalleryPage() {
  const user        = useAuthStore((s) => s.user);
  const refreshTok  = useAuthStore((s) => s.refreshToken);
  const clear       = useAuthStore((s) => s.clear);
  const nav         = useNavigate();
  const [askLogout, setAskLogout] = useState(false);
  const [intro, setIntro] = useState<GameEntry | null>(null);

  const doLogout = async () => {
    setAskLogout(false);
    if (refreshTok) await authApi.logout(refreshTok).catch(() => {});
    clear();
    nav('/welcome');
  };

  const launchGame = (game: GameEntry) => {
    if (!game.available || !game.route) return;
    setIntro(game);
  };

  if (!user) return null;

  return (
    <div className="screen gg-screen">
      <header className="gg-topbar fade-up">
        <Link to="/profile" className="gg-greet" title="Editar perfil">
          <Avatar char={user.avatar_char} color={user.avatar_color} bg={user.avatar_bg} size={56} name={user.name} />
          <div className="gg-greet-text">
            <div className="dim gg-hello">Hola</div>
            <div className="gg-name">{user.name}</div>
            <div className="dim gg-balance">Saldo: {user.balance.toFixed(2)} {user.currency_code}</div>
          </div>
        </Link>
        <div className="gg-topbar-actions">
          <button className="icon-btn gg-logout-btn"
            onClick={() => setAskLogout(true)}
            title="Cerrar sesión" aria-label="Cerrar sesión">
            <Icon name="logout" size={18} />
          </button>
        </div>
      </header>

      <div className="scroll gg-body">
        <div className="gg-content">
          {/* Hero / marca */}
          <div className="gg-hero fade-up d1">
            <div className="eyebrow">INKA GAMES</div>
            <h1 className="gg-heading">Elige tu pichanga</h1>
            <p className="dim gg-sub">
              Juegos rápidos para jugar con tu causa, donde estés.
            </p>
          </div>

          {/* Catálogo */}
          <div className="gg-eyebrow fade-up d2">JUEGOS DISPONIBLES</div>
          <div className="gg-grid fade-up d3">
            {GAMES.map((g) => (
              <button
                key={g.id}
                type="button"
                disabled={!g.available}
                onClick={() => launchGame(g)}
                className={'gg-card' + (g.available ? '' : ' gg-card-soon')}
              >
                {/* Fondo con imagen + overlay para legibilidad. */}
                <div
                  className="gg-card-bg"
                  style={{ backgroundImage: `url(${g.coverImage})` }}
                  aria-hidden
                />
                <div className="gg-card-overlay" aria-hidden />

                {/* Contenido sobre el fondo */}
                <div className="gg-card-content">
                  <div className="gg-card-top">
                    <div className="gg-card-icon" style={{
                      filter: g.available
                        ? `drop-shadow(0 6px 18px ${g.accent}66)`
                        : 'grayscale(.6) opacity(.55)',
                    }}>
                      <Avatar char={g.iconChar} color={g.color} bg={g.bg} size={56} name={g.name} />
                    </div>
                    {g.available
                      ? <span className="gg-card-pill" style={{
                          color: '#fff',
                          borderColor: `color-mix(in oklab, ${g.accent} 60%, var(--border))`,
                          background: `color-mix(in oklab, ${g.accent} 35%, transparent)`,
                          backdropFilter: 'blur(8px)',
                        }}>
                          <Icon name={g.badgeIcon} size={12} color="currentColor" stroke={2.2} />
                          Jugar
                        </span>
                      : <span className="gg-card-pill gg-card-pill-soon">Próximamente</span>}
                  </div>

                  <div className="gg-card-body">
                    <div className="gg-card-name">{g.name}</div>
                    <div className="gg-card-tag">{g.tagline}</div>
                    <div className="gg-card-meta">
                      <span className="gg-card-pill gg-card-pill-meta">
                        <Icon name="users" size={12} color="currentColor" stroke={2.2} />
                        {g.minPlayers}-{g.maxPlayers}
                      </span>
                    </div>
                  </div>
                </div>
              </button>
            ))}
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={askLogout}
        variant="danger"
        title="¿Cerrar sesión?"
        message="Tendrás que iniciar sesión otra vez para volver a jugar."
        confirmLabel="Cerrar sesión"
        cancelLabel="Cancelar"
        onConfirm={doLogout}
        onCancel={() => setAskLogout(false)}
      />

      {intro && (
        <GameIntro
          game={intro}
          onDone={() => {
            if (intro.route) nav(intro.route);
            setIntro(null);
          }}
        />
      )}

      <style>{`
        .gg-screen { display:flex; flex-direction:column; height:100%; }

        .gg-topbar {
          flex:none;
          display:flex; align-items:center; justify-content:space-between;
          gap:14px;
          padding:18px clamp(16px, 4vw, 32px);
          border-bottom:1px solid var(--border);
          background:linear-gradient(180deg,
            color-mix(in oklab, var(--surface-1) 90%, transparent),
            transparent);
        }
        .gg-greet {
          display:flex; align-items:center; gap:14px;
          text-decoration:none; color:inherit;
          padding:6px 10px 6px 6px; border-radius:16px;
          transition:background .15s ease;
          min-width:0;
        }
        .gg-greet:hover { background:color-mix(in oklab, var(--surface-1) 50%, transparent); }
        .gg-greet-text { min-width:0; }
        .gg-hello   { font-size:.78em; }
        .gg-name {
          font-family:var(--font-display); font-weight:700; font-size:1.2em;
          line-height:1.15;
          white-space:nowrap; overflow:hidden; text-overflow:ellipsis;
        }
        .gg-balance { font-size:.76em; }
        .gg-topbar-actions { display:flex; gap:8px; align-items:center; }
        .gg-logout-btn {
          color:var(--text-dim);
          transition:color .15s ease, background .15s ease, border-color .15s ease;
        }
        .gg-logout-btn:hover {
          color:var(--bad);
          border-color:color-mix(in oklab, var(--bad) 50%, var(--border));
          background:color-mix(in oklab, var(--bad) 12%, transparent);
        }

        .gg-body { flex:1; min-height:0; }
        .gg-content {
          width:100%; max-width:1100px; margin:0 auto;
          padding:clamp(20px, 4vw, 36px) clamp(16px, 4vw, 32px) 40px;
        }

        .gg-hero {
          text-align:center;
          margin-bottom:30px;
        }
        .gg-heading {
          font-family:var(--font-display); font-weight:800;
          font-size:clamp(2em, 6vw, 3em);
          letter-spacing:-.02em;
          margin:6px 0 8px;
          background:linear-gradient(120deg, var(--accent), #22d3a8);
          -webkit-background-clip:text;
          background-clip:text;
          -webkit-text-fill-color:transparent;
        }
        .gg-sub {
          font-size:clamp(.92em, 1.5vw, 1.05em);
          max-width:480px; margin:0 auto;
        }

        .gg-eyebrow {
          font-family:var(--font-display); font-weight:600; font-size:.74em;
          letter-spacing:.24em; text-transform:uppercase;
          color:var(--accent);
          margin-bottom:14px;
          display:block;
        }

        .gg-grid {
          display:grid; gap:14px;
          grid-template-columns:1fr;
        }
        @media (min-width: 640px)  { .gg-grid { grid-template-columns:repeat(2, 1fr); } }
        @media (min-width: 1024px) { .gg-grid { grid-template-columns:repeat(3, 1fr); } }

        .gg-card {
          position:relative;
          display:flex;
          padding:0;
          background:var(--surface-1);
          border:1px solid var(--border);
          border-radius:var(--radius);
          text-align:left; color:var(--text); font:inherit; cursor:pointer;
          transition:transform .15s ease, border-color .15s ease, box-shadow .2s ease;
          min-height:220px;
          overflow:hidden;
          isolation:isolate;
        }
        .gg-card:hover:not(:disabled) {
          transform:translateY(-3px);
          border-color:color-mix(in oklab, var(--accent) 50%, var(--border));
          box-shadow:0 14px 36px -16px rgba(0,0,0,.6);
        }
        .gg-card:disabled { cursor:not-allowed; }
        .gg-card-soon { opacity:.78; }

        .gg-card-bg {
          position:absolute; inset:0; z-index:0;
          background-size:cover;
          background-position:center;
          transition:transform .35s ease, filter .25s ease;
        }
        .gg-card:hover:not(:disabled) .gg-card-bg { transform:scale(1.06); }
        .gg-card-soon .gg-card-bg { filter:grayscale(.6) opacity(.6); }
        .gg-card-overlay {
          position:absolute; inset:0; z-index:1;
          background:
            linear-gradient(180deg, rgba(8,8,11,0) 30%, rgba(8,8,11,.85) 95%),
            linear-gradient(180deg, rgba(8,8,11,.35) 0%, rgba(8,8,11,0) 40%);
        }

        .gg-card-content {
          position:relative; z-index:2;
          display:flex; flex-direction:column; justify-content:space-between;
          width:100%; padding:16px;
          gap:12px;
        }
        .gg-card-top {
          display:flex; align-items:flex-start; justify-content:space-between;
          gap:10px;
        }
        .gg-card-icon { flex:none; transition:filter .2s ease; }

        .gg-card-body { min-width:0; }
        .gg-card-name {
          font-family:var(--font-display); font-weight:800; font-size:1.4em;
          letter-spacing:-.01em;
          color:#fff;
          text-shadow:0 2px 10px rgba(0,0,0,.5);
        }
        .gg-card-tag {
          font-size:.86em; line-height:1.35;
          color:rgba(255,255,255,.78);
          margin-top:3px;
          overflow:hidden; text-overflow:ellipsis;
          display:-webkit-box;
          -webkit-line-clamp:2;
          -webkit-box-orient:vertical;
        }
        .gg-card-meta {
          display:flex; gap:6px; flex-wrap:wrap;
          margin-top:10px;
        }
        .gg-card-pill {
          display:inline-flex; align-items:center; gap:4px;
          padding:4px 10px; border-radius:999px;
          background:rgba(0,0,0,.45);
          border:1px solid rgba(255,255,255,.15);
          color:rgba(255,255,255,.9);
          font-size:.74em; font-weight:600;
          backdrop-filter:blur(4px);
        }
        .gg-card-pill-meta {
          color:rgba(255,255,255,.7);
        }
        .gg-card-pill-soon {
          color:rgba(255,255,255,.65);
          letter-spacing:.06em;
          font-style:italic;
          font-weight:500;
        }
      `}</style>
    </div>
  );
}
