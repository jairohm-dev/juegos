import { useEffect, useRef, useState } from 'react';
import { Icon } from './Avatar';

interface Props {
  onRefresh: () => Promise<unknown> | void;
  children: React.ReactNode;
  /** Píxeles que el usuario debe tirar hacia abajo para disparar el refresh. */
  threshold?: number;
  /** Si está en true, el gesto se desactiva (útil mientras un modal está abierto, etc). */
  disabled?: boolean;
  /** className extra para el contenedor scrollable. */
  className?: string;
  /** Estilos extra para el contenedor scrollable. */
  style?: React.CSSProperties;
}

/**
 * PullToRefresh — gesto "tirar para recargar".
 *
 * Envuelve un área scrollable. Cuando el usuario está en el tope (scrollTop=0)
 * y arrastra hacia abajo, aparece un indicador circular que rota con el pull.
 * Al pasar el `threshold`, suelta → invoca onRefresh y muestra spinner hasta
 * que la promise resuelve.
 *
 * Diseñado primariamente para móvil (touch events). Los listeners se añaden
 * a través de useEffect con { passive: false } porque necesitamos
 * preventDefault para evitar que el browser haga su propio overscroll/refresh
 * nativo del navegador.
 */
export function PullToRefresh({
  onRefresh, children, threshold = 70, disabled = false, className, style,
}: Props) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const [pull, setPull] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const startY = useRef<number | null>(null);
  const pulling = useRef(false);

  useEffect(() => {
    if (disabled) return;
    const el = scrollRef.current;
    if (!el) return;

    const handleStart = (e: TouchEvent) => {
      if (refreshing) return;
      if (el.scrollTop > 0) { startY.current = null; return; }
      startY.current = e.touches[0].clientY;
      pulling.current = false;
    };

    const handleMove = (e: TouchEvent) => {
      if (refreshing || startY.current === null) return;
      const delta = e.touches[0].clientY - startY.current;
      if (delta <= 0) {
        // El usuario empezó a subir → cancela el pull.
        if (pulling.current) setPull(0);
        pulling.current = false;
        return;
      }
      if (el.scrollTop > 0) {
        // El scroll se movió mientras arrastraba; abortamos.
        startY.current = null;
        pulling.current = false;
        setPull(0);
        return;
      }
      // Damped pull: tira más lento cuanto más arrastra (sensación elástica).
      const damped = Math.pow(delta, 0.82);
      const next = Math.min(threshold * 1.6, damped);
      setPull(next);
      pulling.current = true;
      // preventDefault sólo si efectivamente estamos pulleando, para no romper
      // el scroll horizontal o gestos no relacionados.
      if (next > 3) e.preventDefault();
    };

    const handleEnd = () => {
      if (startY.current === null) return;
      startY.current = null;
      const shouldRefresh = pull >= threshold;
      pulling.current = false;
      if (shouldRefresh) {
        setRefreshing(true);
        setPull(threshold);
        Promise.resolve(onRefresh())
          .catch(() => {})
          .finally(() => {
            setRefreshing(false);
            setPull(0);
          });
      } else {
        setPull(0);
      }
    };

    el.addEventListener('touchstart', handleStart, { passive: true });
    el.addEventListener('touchmove',  handleMove,  { passive: false });
    el.addEventListener('touchend',   handleEnd);
    el.addEventListener('touchcancel', handleEnd);
    return () => {
      el.removeEventListener('touchstart', handleStart);
      el.removeEventListener('touchmove',  handleMove);
      el.removeEventListener('touchend',   handleEnd);
      el.removeEventListener('touchcancel', handleEnd);
    };
  }, [pull, refreshing, threshold, disabled, onRefresh]);

  const progress = Math.min(1, pull / threshold);
  const indicatorY = Math.min(pull, threshold * 1.2) - 36;

  return (
    <div className={'ptr-root ' + (className ?? '')} style={style}>
      <div className="ptr-indicator" aria-hidden
        style={{
          transform: `translate(-50%, ${indicatorY}px)`,
          opacity: pull > 4 || refreshing ? 1 : 0,
        }}>
        <div className={'ptr-icon' + (refreshing ? ' ptr-spinning' : '')}
          style={!refreshing ? { transform: `rotate(${progress * 360}deg)` } : undefined}>
          <Icon name="arrow" size={18} color="var(--accent)" stroke={2.4} />
        </div>
      </div>

      <div ref={scrollRef}
        className={'ptr-scroll'}
        style={{
          transform: `translateY(${pull}px)`,
          transition: startY.current === null && !pulling.current ? 'transform .25s ease' : 'none',
        }}>
        {children}
      </div>

      <style>{`
        .ptr-root {
          position:relative; height:100%; overflow:hidden;
          /* Bloquea el pull-to-refresh nativo del navegador móvil cuando
             estamos en el tope, asi no compite con el nuestro. */
          overscroll-behavior-y:contain;
        }
        .ptr-indicator {
          position:absolute; top:14px; left:50%;
          width:38px; height:38px;
          display:grid; place-items:center;
          border-radius:50%;
          background:var(--surface-1);
          border:1px solid var(--border);
          box-shadow:0 4px 14px -6px rgba(0,0,0,.5);
          pointer-events:none;
          z-index:5;
          transition:opacity .15s ease;
        }
        .ptr-icon {
          /* La flecha del Icon "arrow" apunta a la derecha. Rotamos 90deg
             para que mire hacia abajo (sentido natural del pull). */
          transform:rotate(90deg);
          transition:transform .08s linear;
        }
        .ptr-scroll {
          height:100%; overflow-y:auto; overflow-x:hidden;
          -webkit-overflow-scrolling:touch;
        }
        .ptr-spinning {
          animation:ptrSpin .8s linear infinite;
        }
        @keyframes ptrSpin {
          from { transform:rotate(0deg); }
          to   { transform:rotate(360deg); }
        }
      `}</style>
    </div>
  );
}
