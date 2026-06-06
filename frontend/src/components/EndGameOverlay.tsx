import { useMemo } from 'react';

interface Props {
  /** "won" desde la perspectiva del usuario actual.
   *   - true  → confeti / fuegos artificiales 🎉
   *   - false → caritas tristes 😢 cayendo
   *   - null  → spectator: overlay neutro, sin lluvia */
  won: boolean | null;
  /** Si vino tras eliminación correcta del impostor o por desconexión, etc. */
  reason?: string;
  /** Mensaje principal — "¡Ganó la tripulación!" / "¡Ganó el impostor!" / null */
  title: string;
  subtitle?: string;
}

/**
 * EndGameOverlay — overlay a pantalla completa con animación de "lluvia"
 * (confetti para ganadores, caritas tristes para perdedores) y el título
 * grande del resultado al medio.
 *
 * Z-index alto para tapar todo. Es decorativo: el padre controla su mount/
 * unmount con el ciclo de la ronda (típicamente ~5s antes de volver a lobby).
 */
export function EndGameOverlay({ won, title, subtitle }: Props) {
  // Genera N partículas con propiedades aleatorias estables (useMemo) para que
  // cada cliente vea su propia "lluvia" pero sin reordenarse en cada render.
  const particles = useMemo(() => {
    if (won === null) return [];
    const SYMBOLS_WIN  = ['🎉', '🎊', '✨', '⭐', '🎈', '🥳'];
    const SYMBOLS_LOSE = ['😢', '😭', '😞', '💔', '👎', '😔'];
    const symbols = won ? SYMBOLS_WIN : SYMBOLS_LOSE;
    const count = 70;
    return Array.from({ length: count }, (_, i) => ({
      id: i,
      left:     Math.random() * 100,
      delay:    Math.random() * 1.8,
      duration: 3 + Math.random() * 2.5,
      rotate:   (Math.random() - 0.5) * 720,
      size:     22 + Math.random() * 28,
      symbol:   symbols[Math.floor(Math.random() * symbols.length)],
      drift:    (Math.random() - 0.5) * 50, // px de drift horizontal
    }));
  }, [won]);

  return (
    <div className="eg-overlay" aria-live="polite">
      <div className="eg-bg" />

      {particles.length > 0 && (
        <div className="eg-rain">
          {particles.map((p) => (
            <span
              key={p.id}
              className="eg-particle"
              style={{
                left:              `${p.left}vw`,
                animationDelay:    `${p.delay}s`,
                animationDuration: `${p.duration}s`,
                fontSize:          `${p.size}px`,
                ['--r' as string]:     `${p.rotate}deg`,
                ['--dx' as string]:    `${p.drift}px`,
              } as React.CSSProperties}
            >{p.symbol}</span>
          ))}
        </div>
      )}

      <div className="eg-center">
        <div className="eg-eyebrow">RESULTADO</div>
        <div className={'eg-title' + (won === true ? ' won' : won === false ? ' lost' : '')}>
          {title}
        </div>
        {subtitle && <div className="eg-sub">{subtitle}</div>}
      </div>

      <style>{`
        .eg-overlay {
          position: fixed; inset: 0; z-index: 90;
          pointer-events: none;
          overflow: hidden;
        }
        .eg-bg {
          position: absolute; inset: 0;
          background: radial-gradient(
            ellipse at center,
            rgba(0,0,0,0.55) 0%,
            rgba(0,0,0,0.85) 100%
          );
          backdrop-filter: blur(6px);
          animation: egFade .4s ease-out both;
        }
        .eg-rain {
          position: absolute; inset: 0;
          overflow: hidden;
        }
        .eg-particle {
          position: absolute;
          top: -10vh;
          user-select: none;
          will-change: transform, opacity;
          animation-name: egFall;
          animation-timing-function: linear;
          animation-iteration-count: infinite;
          /* sombra leve para que se vea sobre cualquier fondo */
          text-shadow: 0 2px 6px rgba(0,0,0,.4);
        }
        @keyframes egFall {
          0%   { transform: translate(0, -10vh) rotate(0deg);    opacity: 0; }
          10%  { opacity: 1; }
          90%  { opacity: 1; }
          100% { transform: translate(var(--dx, 0), 110vh) rotate(var(--r, 720deg)); opacity: 0; }
        }
        .eg-center {
          position: absolute;
          inset: 0;
          display: flex; flex-direction: column;
          align-items: center; justify-content: center;
          text-align: center;
          padding: 20px;
          animation: egPop .6s cubic-bezier(.3,1.4,.5,1) both;
        }
        .eg-eyebrow {
          font-family: var(--font-display); font-weight: 700;
          font-size: .82em; letter-spacing: .3em;
          color: var(--accent);
        }
        .eg-title {
          font-family: var(--font-display); font-weight: 800;
          font-size: clamp(2.2em, 7vw, 4.4em);
          letter-spacing: -.02em;
          margin-top: 14px;
          color: var(--text);
          text-shadow: 0 4px 30px rgba(0,0,0,.6);
        }
        .eg-title.won {
          color: var(--ok);
          text-shadow:
            0 0 30px color-mix(in oklab, var(--ok) 60%, transparent),
            0 4px 20px rgba(0,0,0,.6);
        }
        .eg-title.lost {
          color: var(--bad);
          text-shadow:
            0 0 30px color-mix(in oklab, var(--bad) 50%, transparent),
            0 4px 20px rgba(0,0,0,.6);
        }
        .eg-sub {
          margin-top: 18px;
          font-size: clamp(.9em, 2.2vw, 1.15em);
          color: var(--text-dim);
          max-width: 480px;
          line-height: 1.5;
        }
        @keyframes egFade { from { opacity: 0; } to { opacity: 1; } }
        @keyframes egPop {
          from { opacity: 0; transform: translateY(8px) scale(.92); }
          to   { opacity: 1; transform: none; }
        }
      `}</style>
    </div>
  );
}
