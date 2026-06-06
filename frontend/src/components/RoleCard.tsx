import { useState } from 'react';
import { Icon } from './Avatar';

interface Props {
  role: 'crew' | 'impostor';
  word?: string;
  hintFirst?: string;
  hintLength?: number;
  showCategory?: string; // nombre/slug de la categoría si está activo
  /** Pistas específicas de la palabra (impostor only). Frases descriptivas
   *  cortas elegidas en backend (2-3) para que el impostor pueda inferir. */
  wordHints?: string[];
  onReady: () => void;
}

/**
 * Carta secreta con animación de flip. El dorso muestra "Toca para revelar".
 * El frente muestra el rol y la palabra (o las pistas si eres impostor).
 */
export function RoleCard({ role, word, hintFirst, hintLength, showCategory, wordHints, onReady }: Props) {
  const [flipped, setFlipped] = useState(false);
  const impostor = role === 'impostor';

  return (
    <div className="rolecard-wrap">
      <div
        className={'rolecard' + (flipped ? ' flipped' : '')}
        onClick={() => !flipped && setFlipped(true)}
      >
        {/* DORSO */}
        <div className="face back">
          <div className="back-icon">
            <Icon name="eye" size={36} color="var(--accent)" />
          </div>
          <div className="back-title">Toca para revelar</div>
          <div className="back-sub">Mira tu rol a solas</div>
          <div className="back-shine" />
        </div>

        {/* FRENTE */}
        <div className={'face front' + (impostor ? ' bad' : '')}>
          {impostor ? (
            <>
              <div className="role-badge bad">
                <Icon name="eye" size={28} color="var(--bad)" />
              </div>
              <div className="role-title bad">IMPOSTOR</div>
              <div className="role-sub">No conoces la palabra. Da pistas vagas y no te delates.</div>
              <div className="hints">
                {showCategory && <span className="chip on">{showCategory}</span>}
                {hintFirst && <span className="chip">Empieza por <b style={{ color: 'var(--text)', marginLeft: 4 }}>{hintFirst}</b></span>}
                {hintLength && <span className="chip"><b style={{ color: 'var(--text)' }}>{hintLength}</b>&nbsp;letras</span>}
              </div>
              {wordHints && wordHints.length > 0 && (
                <div className="word-hints">
                  {wordHints.map((h, i) => (
                    <span key={i} className="word-hint-chip">{h}</span>
                  ))}
                </div>
              )}
            </>
          ) : (
            <>
              <div className="eyebrow">Tu palabra secreta</div>
              <div className="word">{word}</div>
              {showCategory && <span className="chip on" style={{ marginTop: 12 }}>{showCategory}</span>}
              <div className="role-sub" style={{ marginTop: 14 }}>
                Da una pista <b style={{ color: 'var(--text)' }}>relacionada</b> sin decir la palabra.
              </div>
            </>
          )}
        </div>
      </div>

      <button className="btn" disabled={!flipped} onClick={onReady} style={{ marginTop: 18 }}>
        {flipped ? 'Estoy listo' : 'Toca la carta primero'}
        {flipped && <Icon name="arrow" size={18} color="#fff" />}
      </button>

      <style>{`
        .rolecard-wrap {
          display: flex; flex-direction: column; align-items: stretch; gap: 0;
        }
        .rolecard {
          position: relative;
          width: 100%;
          height: 320px;
          perspective: 1400px;
          cursor: pointer;
        }
        .face {
          position: absolute; inset: 0;
          display: flex; flex-direction: column; align-items: center; justify-content: center;
          border-radius: var(--radius-lg);
          padding: 24px; text-align: center;
          backface-visibility: hidden;
          transition: transform 0.7s cubic-bezier(.4, 1.2, .5, 1);
          box-shadow: var(--shadow);
        }
        .face.back {
          background:
            radial-gradient(circle at 30% 20%, color-mix(in oklab, var(--accent) 25%, transparent), transparent 60%),
            linear-gradient(160deg, var(--surface-2), var(--surface-1));
          border: 1px solid var(--border-strong);
          transform: rotateY(0deg);
        }
        .face.front {
          background: linear-gradient(160deg, var(--surface-2), var(--surface-1));
          border: 1px solid var(--border);
          transform: rotateY(180deg);
        }
        .face.front.bad {
          background: linear-gradient(160deg, #1d1117, #140d10);
          border-color: color-mix(in oklab, var(--bad) 40%, transparent);
        }
        .rolecard.flipped .face.back  { transform: rotateY(-180deg); }
        .rolecard.flipped .face.front { transform: rotateY(0deg); }

        .back-icon {
          width: 76px; height: 76px; border-radius: 20px;
          background: var(--surface-3); display: grid; place-items: center;
          box-shadow: 0 10px 28px -10px var(--accent);
        }
        .back-title {
          font-family: var(--font-display); font-weight: 700; font-size: 1.3em;
          margin-top: 22px;
        }
        .back-sub { color: var(--text-dim); font-size: .86em; margin-top: 6px; }
        .back-shine {
          position: absolute; inset: 0; border-radius: var(--radius-lg);
          pointer-events: none; overflow: hidden;
        }
        .back-shine::before {
          content: '';
          position: absolute; top: -50%; left: -50%; width: 200%; height: 200%;
          background: linear-gradient(120deg, transparent 30%, rgba(255,255,255,0.08) 50%, transparent 70%);
          animation: shineMove 4s linear infinite;
        }
        @keyframes shineMove {
          from { transform: translate(-30%, -30%); }
          to   { transform: translate(30%, 30%); }
        }

        .role-badge {
          width: 64px; height: 64px; border-radius: 18px;
          display: grid; place-items: center;
        }
        .role-badge.bad { background: color-mix(in oklab, var(--bad) 22%, transparent); }
        .role-title {
          font-family: var(--font-display); font-weight: 700;
          font-size: 2em; letter-spacing: -.02em; margin-top: 14px;
        }
        .role-title.bad { color: var(--bad); }
        .role-sub { color: var(--text-dim); font-size: .88em; margin-top: 6px; max-width: 280px; line-height: 1.45; }
        .word {
          font-family: var(--font-display); font-weight: 700;
          font-size: 2.6em; letter-spacing: -.02em; margin: 10px 0 4px;
        }
        .eyebrow {
          font-family: var(--font-display); font-weight: 600; font-size: .72em;
          letter-spacing: .22em; text-transform: uppercase; color: var(--accent);
        }
        .hints {
          display: flex; gap: 8px; flex-wrap: wrap;
          justify-content: center; margin-top: 16px;
        }
        .word-hints {
          display: flex; flex-wrap: wrap; gap: 6px; justify-content: center;
          margin: 14px 0 0; max-width: 320px;
        }
        .word-hint-chip {
          font-size: .88em; font-weight: 600; color: var(--text);
          padding: 6px 12px;
          background: color-mix(in oklab, var(--bad) 14%, var(--surface-2));
          border: 1px solid color-mix(in oklab, var(--bad) 30%, var(--border));
          border-radius: 999px;
          letter-spacing: .01em;
        }
      `}</style>
    </div>
  );
}
