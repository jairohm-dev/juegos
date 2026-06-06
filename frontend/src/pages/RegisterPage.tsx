import { FormEvent, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { auth as authApi, me as meApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { ApiException } from '@/api/client';
import { Avatar, AVATAR_BGS, AVATAR_COLORS, CHARACTERS, Icon } from '@/components/Avatar';
import { DatePicker } from '@/components/DatePicker';
import { safeNextPath } from '@/api/url';

/**
 * RegisterPage — wizard de 3 pasos. Empezamos por el avatar (decisión más
 * "divertida" → engancha al usuario), luego identidad (nombre + nacimiento)
 * y por último las credenciales. La idea es que el avatar/nombre estén
 * presentes en cada paso ("eres tú, estás creando tu cuenta") y que el botón
 * final diga "Crear cuenta" — no antes.
 *
 * El submit a /auth/register sólo ocurre cuando confirman el último paso.
 */
const LANGUAGES = [
  { code: 'es', label: 'Español' },
  { code: 'en', label: 'English' },
  { code: 'fr', label: 'Français' },
  { code: 'pt', label: 'Português' },
  { code: 'de', label: 'Deutsch' },
  { code: 'it', label: 'Italiano' },
];

const COUNTRIES = [
  ['PE', 'Perú'], ['AR', 'Argentina'], ['MX', 'México'], ['BR', 'Brasil'],
  ['CO', 'Colombia'], ['CL', 'Chile'], ['ES', 'España'], ['US', 'EE.UU.'],
] as const;
const CURRENCIES = ['PEN', 'USD', 'EUR', 'MXN', 'COP', 'ARS', 'CLP', 'BRL'];

type Step = 0 | 1 | 2;

const STEP_META: Array<{ label: string; sub: string }> = [
  { label: 'Tu avatar',  sub: 'Cómo te verán los demás' },
  { label: 'Sobre ti',   sub: 'Nombre y fecha de nacimiento' },
  { label: 'Tu cuenta',  sub: 'Correo y contraseña' },
];

export function RegisterPage() {
  const nav = useNavigate();
  const [params] = useSearchParams();
  const next = safeNextPath(params.get('next'));

  const setTokens = useAuthStore((s) => s.setTokens);
  const setUser = useAuthStore((s) => s.setUser);

  // Avatar: defaults aleatorios para que cada usuario empiece único.
  const [char, setChar] = useState<typeof CHARACTERS[number]>(
    () => CHARACTERS[Math.floor(Math.random() * CHARACTERS.length)],
  );
  const [bg, setBg] = useState<string>(
    () => AVATAR_BGS[Math.floor(Math.random() * AVATAR_BGS.length)],
  );
  const [color, setColor] = useState<string>(
    () => AVATAR_COLORS[Math.floor(Math.random() * AVATAR_COLORS.length)],
  );

  // Identidad
  const [name, setName] = useState('');
  const [birth, setBirth] = useState('');

  // Credenciales
  const [email, setEmail] = useState('');
  const [pass, setPass] = useState('');
  const [showPass, setShowPass] = useState(false);

  // Preferencias regionales — defaults razonables; se ven en step 2 (colapsado).
  const [lang, setLang] = useState('es');
  const [country, setCountry] = useState('PE');
  const [currency, setCurrency] = useState('PEN');
  const [showRegional, setShowRegional] = useState(false);

  const [step, setStep] = useState<Step>(0);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);

  // Edad mínima 18 (también validada en backend).
  const ageOK = (() => {
    if (!birth) return false;
    const [y, m, d] = birth.split('-').map(Number);
    const b = new Date(y, m - 1, d);
    const t = new Date();
    let age = t.getFullYear() - b.getFullYear();
    const md = t.getMonth() - b.getMonth();
    if (md < 0 || (md === 0 && t.getDate() < b.getDate())) age--;
    return age >= 18;
  })();

  // Validación por paso — el botón principal sólo se habilita si el paso actual está OK.
  const step0OK = !!char && !!bg && !!color;
  const step1OK = name.trim().length > 0 && !!birth && ageOK;
  const step2OK = /\S+@\S+/.test(email) && pass.length >= 8;
  const stepOK = step === 0 ? step0OK : step === 1 ? step1OK : step2OK;

  const goNext = () => {
    setErr(null);
    if (!stepOK) return;
    if (step < 2) setStep((s) => (s + 1) as Step);
    else void submit();
  };
  const goBack = () => {
    setErr(null);
    if (step === 0) nav('/welcome');
    else setStep((s) => (s - 1) as Step);
  };

  const submit = async (ev?: FormEvent) => {
    ev?.preventDefault();
    ev?.stopPropagation();
    if (!step2OK || !step1OK) return;
    if (submitting.current) return;
    submitting.current = true;
    setErr(null); setBusy(true);
    try {
      await authApi.register({
        name, email, password: pass,
        birth_date: birth,
        country_code: country,
        currency_code: currency,
        avatar_char: char,
        avatar_bg: bg,
        avatar_color: color,
        lang_code: lang,
      });
      const tokens = await authApi.login({
        email, password: pass, platform: 'web',
        device_name: navigator.userAgent.slice(0, 80),
      });
      setTokens(tokens);
      const u = await meApi.get();
      setUser(u);
      nav(next, { replace: true });
    } catch (e) {
      setErr(e instanceof ApiException ? e.message : 'Error al registrarte');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  // Enter avanza paso (o submit en el último).
  const onFormKeyDown = (e: React.KeyboardEvent<HTMLFormElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      const target = e.target as HTMLElement;
      if (target.tagName === 'TEXTAREA') return;
      e.preventDefault();
      if (stepOK && !busy) goNext();
    }
  };

  const ctaLabel =
    busy ? 'Creando…' :
    step === 0 ? 'Siguiente' :
    step === 1 ? 'Siguiente' :
    'Crear cuenta';

  return (
    <div className="auth-screen reg-screen">
      <div className="mesh-bg" aria-hidden>
        <div className="orb o1" />
        <div className="orb o2" />
        <div className="orb o3" />
      </div>

      <form onSubmit={(e) => { e.preventDefault(); goNext(); }}
        onKeyDown={onFormKeyDown} className="reg-card glass-card">
        <button type="button" className="card-back" aria-label="Volver" onClick={goBack}>
          <Icon name="back" size={20} />
        </button>

        {/* Progreso */}
        <div className="reg-progress">
          {STEP_META.map((s, i) => (
            <div key={i} className={'reg-step' + (i === step ? ' active' : '') + (i < step ? ' done' : '')}>
              <div className="reg-step-dot">
                {i < step ? <Icon name="check" size={14} color="#fff" stroke={3} /> : i + 1}
              </div>
              <div className="reg-step-label">{s.label}</div>
            </div>
          ))}
          <div className="reg-progress-track">
            <div className="reg-progress-fill" style={{ width: `${(step / 2) * 100}%` }} />
          </div>
        </div>

        {/* Cabecera dinámica con avatar siempre visible — sensación de "eres tú" */}
        <div className="reg-head">
          <div className="reg-avatar-wrap">
            <div className="reg-avatar-glow" aria-hidden />
            <div className="reg-avatar-inner">
              <Avatar char={char} color={color} bg={bg}
                size={step === 0 ? 112 : 72} name={name || 'tú'} />
            </div>
          </div>
          <div style={{ minWidth: 0, flex: 1 }}>
            <div className="eyebrow welcome-eyebrow">Paso {step + 1} de 3</div>
            <h1 className="auth-title" style={{ marginTop: 6 }}>
              {step === 0 && '¿Cómo te ves?'}
              {step === 1 && (name.trim() ? `Hola, ${name.trim().split(' ')[0]}` : '¿Cómo te llamas?')}
              {step === 2 && 'Casi listo'}
            </h1>
            <p className="auth-sub" style={{ marginTop: 4 }}>{STEP_META[step].sub}</p>
          </div>
        </div>

        {/* Cuerpo por paso */}
        <div className="reg-body" key={step}>

          {step === 0 && (
            <div className="stack" style={{ gap: 16 }}>
              <div className="field">
                <label>Personaje</label>
                <div className="char-grid">
                  {CHARACTERS.map((c) => (
                    <button type="button" key={c} onClick={() => setChar(c)}
                      className={'char-cell' + (char === c ? ' on' : '')}
                      aria-pressed={char === c}>
                      <Avatar char={c} color={color} bg={bg} size={48} name={c} />
                    </button>
                  ))}
                </div>
              </div>
              <SwatchRow label="Color de fondo" colors={AVATAR_BGS} value={bg} onChange={setBg} />
              <SwatchRow label="Color del personaje" colors={AVATAR_COLORS} value={color} onChange={setColor} />
            </div>
          )}

          {step === 1 && (
            <div className="stack" style={{ gap: 14 }}>
              <div className="field">
                <label>Nombre</label>
                <input className="input" value={name} onChange={(e) => setName(e.target.value)}
                  placeholder="¿Cómo te llamas?" maxLength={18} autoFocus required />
              </div>
              <DatePicker value={birth} onChange={setBirth} minAge={18} required />
              {birth && !ageOK && (
                <div className="dim" style={{ fontSize: '.85em', color: 'var(--bad)' }}>
                  Debes tener al menos 18 años.
                </div>
              )}
            </div>
          )}

          {step === 2 && (
            <div className="stack" style={{ gap: 14 }}>
              <div className="field">
                <label>Correo</label>
                <input className="input" type="email" value={email} autoFocus
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="tu@correo.com" required />
              </div>
              <div className="field">
                <label>Contraseña <span className="dim" style={{ fontSize: '.85em', fontWeight: 400 }}>(mín. 8)</span></label>
                <div style={{ position: 'relative' }}>
                  <input className="input" type={showPass ? 'text' : 'password'} value={pass}
                    minLength={8} required onChange={(e) => setPass(e.target.value)}
                    placeholder="Algo difícil de adivinar"
                    style={{ paddingRight: 46 }} />
                  <button type="button" onClick={() => setShowPass((s) => !s)}
                    aria-label={showPass ? 'Ocultar contraseña' : 'Mostrar contraseña'}
                    style={{ position: 'absolute', right: 6, top: '50%', transform: 'translateY(-50%)',
                      width: 36, height: 36, display: 'grid', placeItems: 'center', background: 'transparent',
                      border: 0, cursor: 'pointer',
                      color: showPass ? 'var(--accent)' : 'var(--text-faint)' }}>
                    <Icon name="eye" size={19} />
                  </button>
                </div>
              </div>

              <button type="button" className="reg-more-toggle"
                onClick={() => setShowRegional((s) => !s)}
                aria-expanded={showRegional}>
                <span>Idioma, país y moneda</span>
                <Icon name={showRegional ? 'close' : 'arrow'} size={16} />
              </button>

              {showRegional && (
                <div className="stack" style={{ gap: 12, animation: 'regionalIn .2s ease' }}>
                  <div className="field">
                    <label>Idioma</label>
                    <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                      {LANGUAGES.map((l) => (
                        <button type="button" key={l.code} onClick={() => setLang(l.code)}
                          className={'chip' + (lang === l.code ? ' on' : '')}>
                          {l.label}
                        </button>
                      ))}
                    </div>
                  </div>
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
                    <div className="field">
                      <label>País</label>
                      <select className="input" value={country} onChange={(e) => setCountry(e.target.value)}>
                        {COUNTRIES.map(([code, label]) => <option key={code} value={code}>{label}</option>)}
                      </select>
                    </div>
                    <div className="field">
                      <label>Moneda</label>
                      <select className="input" value={currency} onChange={(e) => setCurrency(e.target.value)}>
                        {CURRENCIES.map((c) => <option key={c} value={c}>{c}</option>)}
                      </select>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}

          {err && <div className="error" style={{ marginTop: 12 }}>{err}</div>}
        </div>

        <div className="reg-footer">
          <button type="submit" className="btn-3d" disabled={!stepOK || busy}>
            {ctaLabel}
            {!busy && <Icon name="arrow" size={18} color="#fff" />}
          </button>
          {step === 0 && (
            <Link to={`/login?next=${encodeURIComponent(next)}`} className="btn-3d ghost"
              style={{ textDecoration: 'none' }}>
              Ya tengo cuenta
            </Link>
          )}
        </div>
      </form>

      <style>{`
        .reg-screen{
          display:flex !important;
          justify-content:center; align-items:center;
          padding:24px; overflow:hidden; height:100%;
        }
        .reg-card{
          position:relative;
          width:100%; max-width:480px;
          margin:0 auto; padding:0;
          display:flex; flex-direction:column;
          max-height:min(820px, calc(100vh - 48px));
          animation: regCardIn .35s cubic-bezier(.2,.9,.3,1.1);
        }
        @keyframes regCardIn {
          from { opacity:0; transform: translateY(8px) scale(.98); }
          to   { opacity:1; transform:none; }
        }

        .card-back{
          position:absolute; top:14px; left:14px; z-index:10;
          width:38px; height:38px; border-radius:12px;
          display:grid; place-items:center;
          background:color-mix(in oklab, var(--surface-2) 80%, transparent);
          border:1px solid var(--border); color:var(--text);
          backdrop-filter:blur(8px); cursor:pointer;
          transition:background .15s ease, transform .15s ease;
        }
        .card-back:hover{ background:var(--surface-3); transform:scale(1.05); }

        /* Progreso */
        .reg-progress{
          position:relative;
          display:flex; justify-content:space-between;
          padding:22px 28px 18px 60px;
          gap:8px;
        }
        .reg-step{
          display:flex; flex-direction:column; align-items:center; gap:6px;
          flex:1; position:relative; z-index:2;
          color:var(--text-faint); transition:color .2s ease;
        }
        .reg-step.active, .reg-step.done{ color:var(--text); }
        .reg-step-dot{
          width:30px; height:30px; border-radius:50%;
          background:var(--surface-2); border:1.5px solid var(--border);
          display:grid; place-items:center;
          font-weight:800; font-size:.85em;
          transition:background .2s ease, border-color .2s ease, transform .2s ease;
        }
        .reg-step.active .reg-step-dot{
          background:var(--accent); color:#fff; border-color:var(--accent);
          transform:scale(1.08);
          box-shadow:0 6px 16px -6px var(--accent);
        }
        .reg-step.done .reg-step-dot{
          background:color-mix(in oklab, var(--ok) 80%, transparent);
          border-color:var(--ok); color:#fff;
        }
        .reg-step-label{
          font-size:.72em; font-weight:700; letter-spacing:.04em;
        }
        .reg-progress-track{
          position:absolute; left:74px; right:42px; top:35px; height:2px;
          background:var(--border); border-radius:2px; z-index:1;
        }
        .reg-progress-fill{
          height:100%; background:var(--accent); border-radius:2px;
          transition:width .35s cubic-bezier(.2,.9,.3,1.1);
        }

        /* Cabecera con avatar */
        .reg-head{
          display:flex; align-items:center; gap:16px;
          padding:6px 28px 18px;
          border-bottom:1px solid var(--border);
        }
        .reg-avatar-wrap{ position:relative; flex:none;
          transition: transform .3s cubic-bezier(.2,.9,.3,1.1); }
        .reg-avatar-glow{
          position:absolute; inset:-22px; pointer-events:none;
          background:radial-gradient(circle at center,
            color-mix(in oklab, var(--accent) 35%, transparent) 0%, transparent 60%);
          filter:blur(20px); z-index:-1;
        }
        .reg-avatar-inner{
          animation:floatY 4.5s ease-in-out infinite;
          filter:drop-shadow(0 12px 22px rgba(0,0,0,0.4));
        }

        /* Body: scroll interno, anim al cambiar de paso */
        .reg-body{
          flex:1; min-height:0;
          padding:20px 28px;
          overflow-y:auto;
          animation: stepIn .26s ease-out;
        }
        @keyframes stepIn {
          from { opacity:0; transform: translateX(10px); }
          to   { opacity:1; transform:none; }
        }
        .reg-body::-webkit-scrollbar{ width:6px; }
        .reg-body::-webkit-scrollbar-thumb{ background:var(--border-strong); border-radius:3px; }

        .reg-footer{
          flex:none;
          padding:14px 28px 22px;
          border-top:1px solid var(--border);
          display:flex; flex-direction:column; gap:10px;
          background:linear-gradient(180deg,
            color-mix(in oklab, var(--surface-2) 60%, transparent),
            var(--surface-1));
          border-radius:0 0 24px 24px;
        }

        /* Step 0: grid de personajes */
        .char-grid{
          display:grid; grid-template-columns:repeat(4, 1fr);
          gap:10px; width:100%;
        }
        .char-cell{
          aspect-ratio:1; width:100%;
          display:grid; place-items:center;
          border-radius:14px; padding:4px;
          background:var(--surface-2); border:1.5px solid var(--border);
          cursor:pointer; transition:transform .12s ease, border-color .15s ease, background .15s ease;
        }
        .char-cell:hover{ transform:translateY(-1px); border-color:color-mix(in oklab, var(--accent) 40%, var(--border)); }
        .char-cell.on{
          background:var(--surface-3);
          border-color:var(--accent);
          box-shadow:0 6px 14px -8px var(--accent);
        }
        .char-cell > div{ width:100%; height:auto; }

        .swatch-grid{
          display:grid; grid-template-columns:repeat(8, 1fr);
          gap:8px; width:100%;
        }

        /* Toggle "más" en step 2 */
        .reg-more-toggle{
          display:flex; align-items:center; justify-content:space-between;
          gap:8px; padding:10px 12px; margin-top:4px;
          background:transparent; border:1px dashed var(--border);
          border-radius:10px; color:var(--text-dim);
          font:inherit; font-weight:600; cursor:pointer;
          transition:background .15s ease, border-color .15s ease;
        }
        .reg-more-toggle:hover{
          background:color-mix(in oklab, var(--surface-2) 50%, transparent);
          color:var(--text);
        }
        @keyframes regionalIn {
          from { opacity:0; transform: translateY(-4px); }
          to   { opacity:1; transform:none; }
        }
      `}</style>
    </div>
  );
}

function SwatchRow({ label, colors, value, onChange }: {
  label: string; colors: readonly string[]; value: string; onChange: (c: string) => void;
}) {
  return (
    <div className="field">
      <label>{label}</label>
      <div className="swatch-grid">
        {colors.map((c) => (
          <button type="button" key={c} onClick={() => onChange(c)} aria-label={c}
            style={{
              aspectRatio: '1',
              width: '100%',
              borderRadius: '50%',
              background: c,
              boxShadow: value === c
                ? '0 0 0 2px var(--bg-1), 0 0 0 4px var(--accent)'
                : 'inset 0 0 0 1px #ffffff22',
              transition: 'box-shadow .15s, transform .12s',
              cursor: 'pointer', border: 'none', padding: 0,
            }} />
        ))}
      </div>
    </div>
  );
}
