import { useEffect, useState } from 'react';

interface Props {
  /** Disparado cuando el contador llega a 0. */
  onComplete: () => void;
  /** Segundos a contar. Default 3. */
  from?: number;
}

/**
 * Overlay grande con cuenta atrás 3-2-1-¡YA!. Bloquea la pantalla mientras
 * cuenta. Cubre toda el área del .device.
 */
export function Countdown({ onComplete, from = 3 }: Props) {
  const [n, setN] = useState(from);
  const [phase, setPhase] = useState<'count' | 'go'>('count');

  useEffect(() => {
    if (phase === 'go') {
      const t = window.setTimeout(onComplete, 700);
      return () => window.clearTimeout(t);
    }
    if (n <= 0) {
      setPhase('go');
      return;
    }
    const t = window.setTimeout(() => setN((x) => x - 1), 900);
    return () => window.clearTimeout(t);
  }, [n, phase, onComplete]);

  const showN = phase === 'count' ? n : '¡YA!';
  return (
    <div className="countdown-overlay">
      <div className="countdown-bg" />
      <div className="countdown-text" key={String(showN)}>{showN}</div>
      <style>{`
        .countdown-overlay {
          position: absolute; inset: 0; display: grid; place-items: center;
          z-index: 60; pointer-events: none;
        }
        .countdown-bg {
          position: absolute; inset: 0;
          background: radial-gradient(circle at 50% 50%, color-mix(in oklab, var(--accent) 30%, transparent), transparent 60%),
                      rgba(8, 8, 11, 0.78);
          backdrop-filter: blur(8px);
          animation: cdFade 0.4s ease-out both;
        }
        .countdown-text {
          position: relative;
          font-family: var(--font-display);
          font-weight: 700;
          font-size: 8em;
          letter-spacing: -0.04em;
          color: var(--text);
          text-shadow: 0 12px 40px color-mix(in oklab, var(--accent) 60%, transparent);
          animation: cdPop 0.85s cubic-bezier(.2,1.4,.4,1) both;
        }
        @keyframes cdFade { from { opacity: 0; } to { opacity: 1; } }
        @keyframes cdPop {
          0%   { opacity: 0; transform: scale(.4); }
          30%  { opacity: 1; transform: scale(1.18); }
          60%  { transform: scale(.95); }
          100% { transform: scale(1); }
        }
      `}</style>
    </div>
  );
}
