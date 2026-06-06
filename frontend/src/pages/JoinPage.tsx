import { useEffect, useRef, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { roomsApi, gamesApi } from '@/api/endpoints';
import { useAuthStore } from '@/state/auth';
import { ApiException } from '@/api/client';
import { Icon } from '@/components/Avatar';
import { UserBadge } from '@/components/UserBadge';

// Mantener sincronizado con backend: random.RoomCode(6) en application/room/service.go.
const SIZE = 6;

export function JoinPage() {
  const params = useParams<{ code?: string }>();
  const [search] = useSearchParams();
  const nav = useNavigate();
  const isAuth = useAuthStore((s) => s.isAuthenticated());

  const codeFromURL = (params.code ?? search.get('code') ?? '').toUpperCase();
  const tokenFromURL = search.get('token') ?? '';

  const [digits, setDigits] = useState<string[]>(
    Array.from({ length: SIZE }, (_, i) => codeFromURL[i] ?? ''),
  );
  const [pin, setPin] = useState('');
  const [needPin, setNeedPin] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState(false);
  // unavailable se setea sólo cuando llegamos por un link de invitación
  // (codeFromURL o token) y el join automático falla con un motivo terminal:
  // sala inexistente, cancelada, ya empezó sin permitir spectadores o llena.
  // En ese caso mostramos un card prominente en vez del input + error chico.
  const [unavailable, setUnavailable] = useState<null | { title: string; sub: string }>(null);
  const refs = useRef<(HTMLInputElement | null)[]>([]);
  const cameFromInvite = Boolean(tokenFromURL) || codeFromURL.length === SIZE;

  // Navegación contextual del botón "atrás":
  //  - Si el usuario llegó por un INVITE LINK directo (/r/CODE), no tiene un
  //    "previo" relevante; lo volvemos al catálogo de juegos.
  //  - Si llegó haciendo click en "Unirse con código" desde dentro de un juego
  //    (/games/impostor → /join), el atrás natural es volver a esa página, así
  //    que usamos history back. Si por algún motivo no hay history, fallback /.
  const goBack = () => {
    if (cameFromInvite) {
      nav('/', { replace: true });
      return;
    }
    // history.length > 1 implica que vino navegando — usamos back nativo.
    if (window.history.length > 1) {
      nav(-1);
    } else {
      nav('/');
    }
  };

  // Redirige al login conservando la URL destino
  useEffect(() => {
    if (!isAuth) {
      const target = encodeURIComponent(window.location.pathname + window.location.search);
      nav(`/login?next=${target}`, { replace: true });
    }
  }, [isAuth, nav]);

  // Auto-intento si llegó por URL completa
  useEffect(() => {
    if (!isAuth) return;
    if (tokenFromURL) void tryJoin({ token: tokenFromURL });
    else if (codeFromURL.length === SIZE) void tryJoin({ code: codeFromURL });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isAuth]);

  const setChar = (i: number, v: string) => {
    const ch = v.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 1);
    setErr(null);
    setDigits((d) => { const n = [...d]; n[i] = ch; return n; });
    if (ch && i < SIZE - 1) refs.current[i + 1]?.focus();
  };
  const onKey = (i: number, e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Backspace' && !digits[i] && i > 0) refs.current[i - 1]?.focus();
  };

  const tryJoin = async (body: { code?: string; token?: string; pin?: string }) => {
    setBusy(true); setErr(null);
    try {
      // Si tenemos sólo un code (sin pin/token), usamos el DISPATCHER multi-
      // juego: el backend prueba Impostor y Tutti, hace el join al que
      // matchee y nos dice a qué página navegar. Así un mismo `/r/CODE`
      // funciona para cualquier juego de la plataforma.
      if (body.code && !body.token && !body.pin) {
        const res = await gamesApi.joinByCode(body.code);
        if (res.game === 'tutti') {
          nav(`/games/tutti-frutti/rooms/${res.room_id}`);
        } else {
          if (res.pending) { setPending(true); return; }
          nav(`/rooms/${res.room_id}`);
        }
        return;
      }
      // Casos con token o pin: van al endpoint legacy del Impostor.
      const res = await roomsApi.join(body);
      if (res.pending) setPending(true);
      else nav(`/rooms/${res.room.id}`);
    } catch (e) {
      if (!(e instanceof ApiException)) {
        setErr('No se pudo unir');
        return;
      }
      // Mensajes humanos según el código que devuelve el backend.
      // Si venimos de un link de invitación y el motivo es terminal,
      // mostramos un card grande en lugar de un error inline.
      if (e.code === 'not_found') {
        if (cameFromInvite) {
          setUnavailable({
            title: 'Sala no disponible',
            sub: 'Este enlace ya no es válido. La sala fue cerrada o nunca existió.',
          });
        } else {
          setErr('Esta sala no existe o ya se cerró.');
        }
      } else if (e.code === 'precondition_failed') {
        const full = /full/i.test(e.message);
        if (cameFromInvite) {
          setUnavailable({
            title: full ? 'La sala está llena' : 'No puedes entrar ahora',
            sub: full
              ? 'No hay más cupos disponibles en esta sala.'
              : 'La sala no está aceptando jugadores en este momento.',
          });
        } else {
          setErr(full
            ? 'La sala ya está llena.'
            : 'La sala no está aceptando jugadores ahora mismo.');
        }
      } else if (e.code === 'insufficient_funds') {
        setErr(e.message);
      } else if (e.code === 'unauthorized' && /pin/i.test(e.message)) {
        setNeedPin(true);
      } else {
        setErr(e.message);
      }
    } finally {
      setBusy(false);
    }
  };

  const go = () => {
    const code = digits.join('');
    if (code.length < SIZE) { setErr('Ingresa el código completo'); return; }
    void tryJoin({ code, pin: pin || undefined });
  };

  if (unavailable) return (
    <div className="screen">
      <div className="topbar">
        <button className="icon-btn" onClick={goBack}><Icon name="back" size={20} /></button>
        <div className="title">Unirse a sala</div>
        <UserBadge size={28} showName={false} />
      </div>
      <div className="scroll pad" style={{
        display: 'flex', flexDirection: 'column', alignItems: 'center',
        justifyContent: 'center', textAlign: 'center', paddingTop: '8%',
      }}>
        <div className="fade-up" style={{
          width: 80, height: 80, borderRadius: 24, display: 'grid', placeItems: 'center',
          background: 'color-mix(in oklab, var(--bad) 18%, transparent)',
          border: '1px solid color-mix(in oklab, var(--bad) 50%, var(--border))',
          marginBottom: 18,
        }}>
          <Icon name="close" size={38} color="var(--bad)" stroke={2.4} />
        </div>
        <h2 className="h2 fade-up d1" style={{ margin: 0 }}>{unavailable.title}</h2>
        <p className="dim fade-up d2" style={{ maxWidth: 360, marginTop: 10 }}>
          {unavailable.sub}
        </p>
        <div className="fade-up d3" style={{
          display: 'flex', gap: 10, marginTop: 26, width: '100%', maxWidth: 360,
        }}>
          <button className="btn ghost" style={{ flex: 1 }} onClick={() => nav('/', { replace: true })}>
            Ver juegos
          </button>
          <button className="btn" style={{ flex: 1 }} onClick={() => {
            setUnavailable(null);
            setDigits(Array.from({ length: SIZE }, () => ''));
            nav('/join', { replace: true });
          }}>
            Otro código
          </button>
        </div>
      </div>
    </div>
  );

  if (pending) return (
    <div className="screen">
      <div className="topbar">
        <button className="icon-btn" onClick={goBack}><Icon name="back" size={20} /></button>
        <div className="title">Esperando aprobación</div>
      </div>
      <div className="scroll pad" style={{ paddingTop: '20%', textAlign: 'center' }}>
        <span className="tdot" /><span className="tdot" style={{ marginLeft: 5 }} /><span className="tdot" style={{ marginLeft: 5 }} />
        <p className="dim" style={{ marginTop: 18 }}>El anfitrión debe aprobar tu ingreso.</p>
      </div>
    </div>
  );

  return (
    <div className="screen">
      <div className="topbar">
        <button className="icon-btn" onClick={goBack}><Icon name="back" size={20} /></button>
        <div className="title">Unirse a sala</div>
        <UserBadge size={28} showName={false} />
      </div>

      <div className="scroll pad" style={{ paddingTop: '8%' }}>
        <div className="fade-up center stack" style={{ alignItems: 'center', gap: 8, marginBottom: 30 }}>
          <div style={{
            width: 64, height: 64, borderRadius: 18, display: 'grid', placeItems: 'center',
            background: 'linear-gradient(140deg,#3b9eff,#1c6fd6)', boxShadow: '0 10px 26px -10px #3b9eff',
          }}>
            <Icon name="users" size={30} color="#fff" />
          </div>
          <h2 className="h2" style={{ marginTop: 8 }}>Código de la sala</h2>
          <p className="dim center" style={{ maxWidth: 280, margin: 0 }}>
            Pídele el código de {SIZE} caracteres a quien creó la sala.
          </p>
        </div>

        <div className="fade-up d2" style={{ display: 'flex', gap: 9, justifyContent: 'center' }}>
          {digits.map((ch, i) => (
            <input key={i} ref={(el) => { refs.current[i] = el; }}
              value={ch}
              onChange={(e) => setChar(i, e.target.value)}
              onKeyDown={(e) => onKey(i, e)}
              inputMode="text" maxLength={1} placeholder="·"
              style={{
                width: 50, height: 62, textAlign: 'center',
                fontFamily: 'var(--font-display)', fontWeight: 700, fontSize: '1.7em',
                borderRadius: 14, background: 'var(--surface-2)',
                border: `1.5px solid ${ch ? 'var(--accent)' : 'var(--border)'}`,
                color: 'var(--text)', outline: 'none', textTransform: 'uppercase',
                transition: 'border-color .15s',
              }} />
          ))}
        </div>

        {needPin && (
          <div className="field fade-up" style={{ marginTop: 18 }}>
            <label>PIN de la sala</label>
            <input className="input" value={pin} onChange={(e) => setPin(e.target.value)}
              minLength={4} maxLength={8} placeholder="1234" />
          </div>
        )}

        {err && <p className="center error" style={{ marginTop: 14 }}>{err}</p>}
      </div>

      <div className="pad" style={{ borderTop: '1px solid var(--border)', background: 'var(--bg-1)' }}>
        <button className="btn" onClick={go} disabled={busy}>
          {busy ? 'Conectando…' : 'Entrar a la sala'}
        </button>
      </div>
    </div>
  );
}
