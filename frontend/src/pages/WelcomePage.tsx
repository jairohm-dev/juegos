import { useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { Avatar, Icon } from '@/components/Avatar';

const FLOATING_AVATARS = [
  { char: 'cat',   color: '#ffe066', bg: '#7c5cff', size: 88, x: -260, y:  -40, depth: 1.0, delay: 0   },
  { char: 'ghost', color: '#1a1a22', bg: '#22d3a8', size: 108, x: -110, y:  -110, depth: 1.4, delay: 0.4 },
  { char: 'robot', color: '#fff',    bg: '#3b9eff', size: 120, x:  120, y:  -90, depth: 1.6, delay: 0.2 },
  { char: 'bean',  color: '#ff8787', bg: '#ffb020', size: 78,  x:  260, y:  -20, depth: 0.9, delay: 0.6 },
  { char: 'fox',   color: '#ffe8d0', bg: '#ff6b6b', size: 70,  x: -300, y:  90,  depth: 0.7, delay: 0.8 },
  { char: 'alien', color: '#d0bfff', bg: '#845ef7', size: 86,  x:  290, y:  100, depth: 1.1, delay: 0.3 },
] as const;

export function WelcomePage() {
  const nav = useNavigate();
  const heroRef = useRef<HTMLDivElement>(null);

  // Parallax: mover los avatares con el mouse para feel 3D
  useEffect(() => {
    const el = heroRef.current;
    if (!el) return;
    let raf = 0;
    let tx = 0, ty = 0;
    const handle = (e: MouseEvent) => {
      const rect = el.getBoundingClientRect();
      const cx = rect.left + rect.width / 2;
      const cy = rect.top + rect.height / 2;
      tx = (e.clientX - cx) / rect.width;
      ty = (e.clientY - cy) / rect.height;
      if (!raf) raf = requestAnimationFrame(apply);
    };
    const apply = () => {
      raf = 0;
      el.style.setProperty('--mx', tx.toFixed(3));
      el.style.setProperty('--my', ty.toFixed(3));
    };
    window.addEventListener('mousemove', handle);
    return () => {
      window.removeEventListener('mousemove', handle);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);

  return (
    <div className="welcome-screen">
      {/* Background mesh gradient */}
      <div className="mesh-bg" aria-hidden>
        <div className="orb o1" />
        <div className="orb o2" />
        <div className="orb o3" />
      </div>

      {/* Hero */}
      <div className="welcome-hero" ref={heroRef}>
        <div className="welcome-avatars" aria-hidden>
          {FLOATING_AVATARS.map((a, i) => (
            <div
              key={i}
              className="float-av"
              style={{
                '--x': `${a.x}px`,
                '--y': `${a.y}px`,
                '--d': a.depth,
                '--delay': `${a.delay}s`,
              } as React.CSSProperties}
            >
              <Avatar char={a.char} color={a.color} bg={a.bg} size={a.size} name={a.char} />
            </div>
          ))}
        </div>

        <div className="welcome-text">
          <div className="eyebrow welcome-eyebrow">Juegos sociales · jugá con tu causa</div>
          <h1 className="welcome-title gradient-text">INKA GAMES</h1>
          <p className="welcome-sub">
            Una <b>cancha de juegos</b> para risas rápidas con tus amigos.<br />
            Impostor, dibujo, palabras… elige y arma la pichanga.
          </p>
        </div>

        <div className="welcome-cta">
          <button className="btn-3d" onClick={() => nav('/register')}>
            Crear cuenta
            <Icon name="arrow" size={20} color="#fff" />
          </button>
          <button className="btn-3d ghost" onClick={() => nav('/login')}>
            Ya tengo cuenta
          </button>
        </div>
      </div>

      <style>{`
        .welcome-screen{
          position:relative;
          width:100%; height:100%;
          display:grid; place-items:center;
          overflow:hidden;
          padding:24px;
        }
        .welcome-hero{
          position:relative; z-index:1;
          display:flex; flex-direction:column; align-items:center; gap:32px;
          max-width:560px; width:100%;
          --mx:0; --my:0;
        }

        /* Avatares flotantes 3D */
        .welcome-avatars{
          position:relative;
          width:100%; height:280px;
          perspective:1200px;
          transform-style:preserve-3d;
        }
        .float-av{
          position:absolute; top:50%; left:50%;
          /* posición base + parallax con mouse */
          transform:
            translate(-50%, -50%)
            translate3d(
              calc(var(--x) + var(--mx) * 40px * var(--d)),
              calc(var(--y) + var(--my) * 30px * var(--d)),
              0
            )
            rotateY(calc(var(--mx) * 12deg))
            rotateX(calc(var(--my) * -10deg));
          animation:floatY 4.5s ease-in-out infinite;
          animation-delay:var(--delay);
          filter:drop-shadow(0 18px 30px rgba(0,0,0,0.4));
          will-change:transform;
        }
        @keyframes floatY{
          0%,100% { translate:0 0; }
          50%     { translate:0 -16px; }
        }
        @media (max-width:700px){
          .welcome-avatars{ height:220px; transform:scale(0.7); }
        }

        .welcome-text{
          text-align:center;
          display:flex; flex-direction:column; align-items:center; gap:14px;
        }
        .welcome-eyebrow{
          padding:6px 14px;
          background:color-mix(in oklab, var(--accent) 16%, transparent);
          border-radius:999px;
        }
        .welcome-title{
          font-family:var(--font-display);
          font-weight:700;
          font-size:clamp(3rem, 8vw, 5.5rem);
          letter-spacing:-0.04em;
          margin:0;
          line-height:1;
          text-shadow:0 0 80px color-mix(in oklab, var(--accent) 30%, transparent);
        }
        .welcome-sub{
          margin:0; color:var(--text-dim);
          font-size:clamp(.95rem, 1.4vw, 1.05rem);
          line-height:1.55; max-width:440px;
        }
        .welcome-sub b{ color:var(--text); }

        .welcome-cta{
          display:grid;
          grid-template-columns:1fr;
          gap:12px;
          width:100%;
          max-width:380px;
        }
        @media (min-width:560px){
          .welcome-cta{
            grid-template-columns:1fr 1fr;
            max-width:520px;
          }
        }
      `}</style>
    </div>
  );
}
