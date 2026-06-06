import { useEffect, useState } from 'react';
import { Avatar } from './Avatar';
import type { GameEntry } from '@/games/catalog';

interface Props {
  game: GameEntry;
  /** Callback al terminar la animación. Si no se pasa, se autodestruye sólo. */
  onDone?: () => void;
  /** Duración total de la intro. Default 1.5s — suficiente para registrar la marca. */
  durationMs?: number;
}

/**
 * GameIntro — overlay corto que aparece al entrar a un juego.
 *
 * Muestra el ícono y nombre del juego con una pequeña animación tipo "pop"
 * y luego desaparece. Sirve para dar feedback "estás entrando a [juego]"
 * sin necesidad de cargar una ruta nueva (es decorativo).
 *
 * Uso típico desde la gallery: setear `intro` state y montar este componente.
 */
export function GameIntro({ game, onDone, durationMs = 1500 }: Props) {
  const [stage, setStage] = useState<'enter' | 'exit'>('enter');

  useEffect(() => {
    const exitT = window.setTimeout(() => setStage('exit'), durationMs - 350);
    const doneT = window.setTimeout(() => onDone?.(), durationMs);
    return () => {
      window.clearTimeout(exitT);
      window.clearTimeout(doneT);
    };
  }, [durationMs, onDone]);

  return (
    <div className={'gi-overlay ' + stage}>
      <div className="gi-bg" />
      <div className="gi-content">
        <div className="gi-eyebrow">CARGANDO</div>
        <div className="gi-avatar" style={{ filter: `drop-shadow(0 0 40px ${game.accent}88)` }}>
          <Avatar
            char={game.iconChar}
            color={game.color}
            bg={game.bg}
            size={150}
            name={game.name}
          />
        </div>
        <div className="gi-name" style={{ color: game.accent }}>{game.name}</div>
        <div className="gi-tag">{game.tagline}</div>
      </div>

      <style>{`
        .gi-overlay {
          position: fixed; inset: 0; z-index: 100;
          display: grid; place-items: center;
          pointer-events: none;
        }
        .gi-bg {
          position: absolute; inset: 0;
          background:
            radial-gradient(ellipse at center,
              color-mix(in oklab, ${game.accent} 10%, var(--bg-1)) 0%,
              var(--bg-1) 70%);
          opacity: 0;
          animation: giBgIn .25s ease-out forwards;
        }
        .gi-overlay.exit .gi-bg {
          animation: giBgOut .35s ease-in forwards;
        }
        .gi-content {
          position: relative;
          display: flex; flex-direction: column; align-items: center;
          gap: 14px;
          padding: 24px;
          opacity: 0;
          transform: scale(.86);
          animation: giIn .45s cubic-bezier(.3,1.4,.5,1) .1s forwards;
        }
        .gi-overlay.exit .gi-content {
          animation: giOut .35s ease-in forwards;
        }
        .gi-eyebrow {
          font-family: var(--font-display);
          font-weight: 700;
          font-size: .8em;
          letter-spacing: .35em;
          color: var(--text-faint);
        }
        .gi-avatar {
          /* leve flotación */
          animation: giFloat 2s ease-in-out infinite;
        }
        .gi-name {
          font-family: var(--font-display);
          font-weight: 800;
          font-size: clamp(2em, 6vw, 3.4em);
          letter-spacing: -.02em;
          margin-top: 6px;
        }
        .gi-tag {
          color: var(--text-dim);
          font-size: .92em;
          text-align: center;
          max-width: 340px;
        }
        @keyframes giBgIn  { to { opacity: 1; } }
        @keyframes giBgOut { to { opacity: 0; } }
        @keyframes giIn {
          to { opacity: 1; transform: none; }
        }
        @keyframes giOut {
          to { opacity: 0; transform: scale(1.06); }
        }
        @keyframes giFloat {
          0%, 100% { transform: translateY(0); }
          50%      { transform: translateY(-8px); }
        }
      `}</style>
    </div>
  );
}
