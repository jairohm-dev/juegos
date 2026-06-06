import { FormEvent, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { auth as authApi, me as meApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { ApiException } from '@/api/client';
import { Avatar, Icon } from '@/components/Avatar';
import { safeNextPath } from '@/api/url';

const LAST_EMAIL_KEY = 'impostor-last-email';

export function LoginPage() {
  const setTokens = useAuthStore((s) => s.setTokens);
  const setUser   = useAuthStore((s) => s.setUser);
  const nav = useNavigate();
  const [params] = useSearchParams();
  const next = safeNextPath(params.get('next'));

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPass, setShowPass] = useState(false);
  const [remember, setRemember] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false); // guard contra double-submit

  useEffect(() => {
    const saved = localStorage.getItem(LAST_EMAIL_KEY);
    if (saved) setEmail(saved);
  }, []);

  const submit = async (ev: FormEvent) => {
    ev.preventDefault();
    ev.stopPropagation();
    if (submitting.current) return;
    submitting.current = true;
    setErr(null); setBusy(true);
    try {
      const tokens = await authApi.login({
        email, password, platform: 'web',
        device_name: navigator.userAgent.slice(0, 80),
      });
      setTokens(tokens);
      if (remember) localStorage.setItem(LAST_EMAIL_KEY, email);
      else localStorage.removeItem(LAST_EMAIL_KEY);
      const u = await meApi.get();
      setUser(u);
      nav(next, { replace: true });
    } catch (e) {
      setErr(e instanceof ApiException ? e.message : 'Error al iniciar sesión');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  const canSubmit = !!email && !!password && !busy;
  const initial = (email[0] || '?').toUpperCase();

  // Render: TODO el formulario (incluido el botón) dentro de un <form> único.
  // Eso evita el "doble submit" cuando el botón estaba fuera del form pero
  // tenía onClick que llamaba al mismo handler.
  // Garantiza que Enter en cualquier input dispare el submit, incluso cuando
  // el botón está disabled o algún input tiene validación HTML5 que lo bloquea.
  const onFormKeyDown = (e: React.KeyboardEvent<HTMLFormElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      const target = e.target as HTMLElement;
      // Permite Enter normal en textarea (no aplica aquí pero por consistencia)
      if (target.tagName === 'TEXTAREA') return;
      e.preventDefault();
      if (canSubmit) void submit(e as any);
    }
  };

  return (
    <div className="auth-screen">
      {/* Mesh background */}
      <div className="mesh-bg" aria-hidden>
        <div className="orb o1" />
        <div className="orb o2" />
        <div className="orb o3" />
      </div>

      <form onSubmit={submit} onKeyDown={onFormKeyDown} className="auth-card glass-card">
        <Link to="/welcome" className="card-back" aria-label="Volver">
          <Icon name="back" size={20} />
        </Link>

        <div className="auth-body">
        <div className="auth-hero">
          <div className="auth-hero-avatar">
            <Avatar char="cat" color="#ffe066" bg="#7c5cff" size={88} name={initial} />
            <div className="auth-hero-badge">{initial}</div>
            <div className="auth-hero-glow" aria-hidden />
          </div>
          <div className="eyebrow welcome-eyebrow">Bienvenido de nuevo</div>
          <h1 className="auth-title">Sigamos jugando</h1>
          <p className="auth-sub">Entra para crear salas, apostar y encontrar al impostor.</p>
        </div>

        <div className="stack" style={{ gap: 14 }}>
          <div className="field">
            <label>Correo</label>
            <input
              className="input"
              type="email" required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="tu@correo.com"
              autoComplete="email"
              autoFocus={!email}
            />
          </div>

          <div className="field">
            <label>Contraseña</label>
            <div style={{ position: 'relative' }}>
              <input
                className="input"
                type={showPass ? 'text' : 'password'}
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Tu contraseña"
                autoComplete="current-password"
                autoFocus={!!email}
                style={{ paddingRight: 46 }}
              />
              <button
                type="button"
                onClick={() => setShowPass((s) => !s)}
                style={{
                  position: 'absolute', right: 6, top: '50%', transform: 'translateY(-50%)',
                  width: 36, height: 36, display: 'grid', placeItems: 'center',
                  color: showPass ? 'var(--accent)' : 'var(--text-faint)',
                }}
                aria-label={showPass ? 'Ocultar contraseña' : 'Mostrar contraseña'}
              >
                <Icon name="eye" size={19} />
              </button>
            </div>
          </div>

          <label
            style={{
              display: 'flex', alignItems: 'center', gap: 10, cursor: 'pointer',
              padding: '4px 0', userSelect: 'none',
            }}
            onClick={(e) => { e.preventDefault(); setRemember((r) => !r); }}
          >
            <span
              className={'switch' + (remember ? ' on' : '')}
              style={{ width: 38, height: 22 }}
            />
            <span style={{ fontSize: '.88em', color: 'var(--text-dim)' }}>Recordar mi correo</span>
          </label>

          {err && <div className="error">{err}</div>}
        </div>
        </div> {/* /.auth-body */}

        <div className="auth-footer">
          <button type="submit" className="btn-3d" disabled={!canSubmit}>
            {busy ? 'Entrando…' : 'Entrar'} {!busy && <Icon name="arrow" size={18} color="#fff" />}
          </button>

          <div className="auth-divider">
            <span>o</span>
          </div>

          <Link
            to={`/register?next=${encodeURIComponent(next)}`}
            className="btn-3d ghost"
            style={{ textDecoration: 'none' }}
          >
            Crear una cuenta nueva <Icon name="arrow" size={18} color="var(--text)" />
          </Link>
        </div>
      </form>

      <style>{`
        .auth-screen{
          position:relative;
          width:100%; height:100%;
          display:flex;
          align-items:center;
          justify-content:center;
          padding:20px;
          overflow:hidden;
        }
        .auth-card{
          position:relative; z-index:1;
          width:100%; max-width:460px;
          padding:0;
          display:flex;
          flex-direction:column;
          max-height:min(720px, calc(100vh - 40px));
        }
        /* Back button dentro de la card */
        .card-back{
          position:absolute; top:14px; left:14px; z-index:10;
          width:38px; height:38px; border-radius:12px;
          display:grid; place-items:center;
          background:color-mix(in oklab, var(--surface-2) 80%, transparent);
          border:1px solid var(--border);
          color:var(--text);
          backdrop-filter:blur(8px);
          transition:background .15s ease, transform .15s ease;
        }
        .card-back:hover{ background:var(--surface-3); transform:scale(1.05); }
        .auth-body{
          flex:1; min-height:0;
          overflow-y:auto;
          padding:60px 32px 16px; /* top extra para no chocar con back btn */
        }
        .auth-body::-webkit-scrollbar{ width:6px; }
        .auth-body::-webkit-scrollbar-thumb{
          background:var(--border-strong); border-radius:3px;
        }
        .auth-footer{
          flex:none;
          padding:16px 32px 24px;
          border-top:1px solid var(--border);
          display:flex; flex-direction:column; gap:12px;
          background:linear-gradient(180deg,
            color-mix(in oklab, var(--surface-2) 60%, transparent),
            var(--surface-1));
          border-radius:0 0 24px 24px;
        }
        .auth-hero{
          text-align:center;
          display:flex; flex-direction:column; align-items:center; gap:10px;
          margin-bottom:24px;
        }
        .auth-hero-avatar{
          position:relative; margin-bottom:8px;
        }
        .auth-hero-badge{
          position:absolute; right:-8px; bottom:-8px;
          width:36px; height:36px; border-radius:50%;
          background:linear-gradient(180deg,
            color-mix(in oklab, var(--accent) 95%, #fff 10%),
            var(--accent));
          display:grid; place-items:center;
          box-shadow:
            0 0 0 3px var(--bg-1),
            0 8px 18px -4px color-mix(in oklab, var(--accent) 60%, transparent);
          font-family:var(--font-display); font-weight:700; color:#fff; font-size:15px;
        }
        .auth-hero-glow{
          position:absolute; inset:-40px; pointer-events:none;
          background:radial-gradient(circle at center,
            color-mix(in oklab, var(--accent) 40%, transparent) 0%,
            transparent 60%);
          filter:blur(20px); z-index:-1;
        }
        .auth-title{
          font-family:var(--font-display); font-weight:700;
          font-size:1.8em; letter-spacing:-.02em; margin:0;
          color:var(--text);
        }
        .auth-sub{
          color:var(--text-dim); font-size:.92em;
          max-width:320px; margin:0; line-height:1.5;
        }
        .auth-divider{
          display:flex; align-items:center; gap:12px;
          color:var(--text-faint); font-size:.78em; font-weight:600;
        }
        .auth-divider::before,
        .auth-divider::after{
          content:''; flex:1; height:1px; background:var(--border);
        }
      `}</style>
    </div>
  );
}
