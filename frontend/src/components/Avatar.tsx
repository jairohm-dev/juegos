import React from 'react';

export type AvatarChar =
  | 'blob' | 'round' | 'ghost' | 'bean' | 'robot' | 'cat'
  | 'fox'  | 'bunny' | 'alien';

interface AvatarProps {
  char?: AvatarChar | string;
  color?: string;
  bg?: string;
  size?: number | string;
  name?: string;
  ring?: boolean;
  checked?: boolean;
  /** ojos con párpado cerrado (durmiendo) — útil para estado offline */
  sleeping?: boolean;
  /** ojos guiñando — estado "votó" */
  winking?: boolean;
}

export const AVATAR_BGS = [
  '#7c5cff', '#ff4d6d', '#22d3a8', '#ffb020',
  '#3b9eff', '#f06595', '#12b886', '#845ef7',
] as const;

export const AVATAR_COLORS = [
  '#ffffff', '#ffe066', '#ff8787', '#74c0fc',
  '#b2f2bb', '#1a1a22', '#ffd8a8', '#d0bfff',
] as const;

export const CHARACTERS: AvatarChar[] = [
  'blob', 'round', 'ghost', 'bean', 'robot', 'cat', 'fox', 'bunny', 'alien',
];

export function Avatar({
  char = 'blob',
  color = '#ffffff',
  bg = '#7c5cff',
  size = 56,
  name = '',
  ring = false,
  checked = false,
  sleeping = false,
  winking = false,
}: AvatarProps) {
  const px = typeof size === 'number' ? `${size}px` : size;
  const wrap: React.CSSProperties = {
    width: px,
    height: px,
    borderRadius: '32%',
    position: 'relative',
    flex: 'none',
    overflow: 'hidden',
    boxShadow: ring
      ? `0 0 0 2px var(--bg-1), 0 0 0 4px ${bg}, 0 12px 24px -10px ${bg}66`
      : `0 8px 18px -10px #000a`,
    transition: 'box-shadow .2s ease, transform .15s ease',
  };
  return (
    <div style={wrap} aria-label={name}>
      <CharSvg char={char as AvatarChar} color={color} bg={bg} sleeping={sleeping} winking={winking} />
      {checked && (
        <div style={{
          position: 'absolute', right: '-3%', bottom: '-3%', width: '40%', height: '40%',
          borderRadius: '50%', background: 'var(--ok)', display: 'grid', placeItems: 'center',
          boxShadow: '0 0 0 2.5px var(--bg-1)',
        }}>
          <Icon name="check" size="62%" color="#04221a" stroke={3.2} />
        </div>
      )}
    </div>
  );
}

interface CharSvgProps {
  char: AvatarChar;
  color: string;
  bg: string;
  sleeping?: boolean;
  winking?: boolean;
}

/**
 * Cada personaje se dibuja sobre un viewBox 100x100 y rellena
 * todo el contenedor. El fondo del avatar también se dibuja dentro
 * para poder hacer "shaping" (ej. orejas de gato sobresalen suavemente).
 */
function CharSvg({ char, color, bg, sleeping, winking }: CharSvgProps) {
  // Gradientes únicos por instancia para mezcla y profundidad
  const id = React.useId().replace(/:/g, '');
  const gradBg = `bg-${id}`;
  const gradBody = `body-${id}`;
  const shadowId = `sh-${id}`;
  const cheekColor = mixToward(color, '#ff4d6d', 0.55);

  return (
    <svg viewBox="0 0 100 100" width="100%" height="100%" style={{ display: 'block' }}>
      <defs>
        <radialGradient id={gradBg} cx="35%" cy="22%" r="80%">
          <stop offset="0%"  stopColor={mixToward(bg, '#ffffff', 0.32)} />
          <stop offset="55%" stopColor={bg} />
          <stop offset="100%" stopColor={mixToward(bg, '#000000', 0.22)} />
        </radialGradient>
        <linearGradient id={gradBody} x1="30%" y1="10%" x2="70%" y2="100%">
          <stop offset="0%" stopColor={mixToward(color, '#ffffff', 0.16)} />
          <stop offset="100%" stopColor={color} />
        </linearGradient>
        <filter id={shadowId} x="-30%" y="-30%" width="160%" height="160%">
          <feGaussianBlur in="SourceAlpha" stdDeviation="1.6" />
          <feOffset dx="0" dy="1.2" result="o" />
          <feComponentTransfer><feFuncA type="linear" slope="0.45" /></feComponentTransfer>
          <feMerge>
            <feMergeNode />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
      </defs>

      {/* Fondo redondeado */}
      <rect x="0" y="0" width="100" height="100" rx="32" ry="32" fill={`url(#${gradBg})`} />

      {/* Cuerpo + cara del personaje */}
      <g filter={`url(#${shadowId})`}>
        <Body char={char} color={color} gradBodyId={gradBody} />
      </g>
      <Face char={char} sleeping={sleeping} winking={winking} cheekColor={cheekColor} />
      <Accessory char={char} color={color} />
    </svg>
  );
}

function Body({ char, color, gradBodyId }: { char: AvatarChar; color: string; gradBodyId: string }) {
  const fill = `url(#${gradBodyId})`;
  switch (char) {
    case 'round':
      return <circle cx="50" cy="52" r="34" fill={fill} />;
    case 'ghost':
      return (
        <path fill={fill}
          d="M22 50a28 28 0 0 1 56 0v28c0 3-3 4.2-5.2 2.1l-4.6-4.2-5.8 4.7c-2.1 1.6-4.3 1.6-6.4 0l-5.8-4.7-5.8 4.7c-2.1 1.6-4.3 1.6-6.4 0l-4.8-4.5c-3 2-6.2 1-6.2-2Z" />
      );
    case 'bean':
      return <rect x="22" y="20" width="56" height="64" rx="28" fill={fill} />;
    case 'robot':
      return (
        <g>
          <rect x="22" y="24" width="56" height="56" rx="14" fill={fill} />
          <rect x="30" y="58" width="40" height="3" rx="1.5" fill={mixToward(color, '#000', 0.4)} opacity="0.4" />
        </g>
      );
    case 'cat':
      return (
        <g>
          {/* orejitas */}
          <path d="M28 30 22 14l18 8Z" fill={fill} />
          <path d="M72 30 78 14l-18 8Z" fill={fill} />
          {/* interior de oreja */}
          <path d="M30 24 26 18l9 4Z" fill={mixToward(color, '#ff4d6d', 0.4)} opacity="0.85" />
          <path d="M70 24 74 18l-9 4Z" fill={mixToward(color, '#ff4d6d', 0.4)} opacity="0.85" />
          <circle cx="50" cy="54" r="32" fill={fill} />
        </g>
      );
    case 'fox':
      return (
        <g>
          {/* orejas puntiagudas */}
          <path d="M24 30 20 10l18 12Z" fill={fill} />
          <path d="M76 30 80 10 62 22Z" fill={fill} />
          <path d="M26 24 24 15l10 6Z" fill={mixToward(color, '#000', 0.45)} opacity="0.7" />
          <path d="M74 24 76 15 66 21Z" fill={mixToward(color, '#000', 0.45)} opacity="0.7" />
          {/* cabeza redondeada-angular */}
          <path d="M50 14c20 0 32 16 32 36 0 22-14 36-32 36S18 72 18 50 30 14 50 14Z" fill={fill} />
          {/* manchita blanca en el hocico */}
          <path d="M50 70c-7 0-12-3-12-8 0-3 3-5 12-5s12 2 12 5c0 5-5 8-12 8Z" fill="#fff" opacity="0.95" />
        </g>
      );
    case 'bunny':
      return (
        <g>
          {/* orejas largas */}
          <rect x="34" y="2"  width="10" height="30" rx="5" fill={fill} />
          <rect x="56" y="2"  width="10" height="30" rx="5" fill={fill} />
          <rect x="36" y="6"  width="6"  height="20" rx="3" fill={mixToward(color, '#ff4d6d', 0.55)} opacity="0.8" />
          <rect x="58" y="6"  width="6"  height="20" rx="3" fill={mixToward(color, '#ff4d6d', 0.55)} opacity="0.8" />
          <circle cx="50" cy="56" r="30" fill={fill} />
        </g>
      );
    case 'alien':
      return (
        <g>
          {/* cabeza grande con barbilla puntiaguda */}
          <path d="M50 14c20 0 30 14 30 28 0 18-14 28-30 38-16-10-30-20-30-38 0-14 10-28 30-28Z" fill={fill} />
        </g>
      );
    default: // blob
      return (
        <path fill={fill}
          d="M50 12c22 0 36 14 36 36s-14 40-36 40S14 74 14 48 28 12 50 12Z" />
      );
  }
}

function Face({ char, sleeping, winking, cheekColor }: {
  char: AvatarChar; sleeping?: boolean; winking?: boolean; cheekColor: string;
}) {
  // Posiciones de cara según el personaje. Tamaños y boca más sobrios.
  const layout: Record<AvatarChar, { eyeY: number; eyeDx: number; mouthY: number; mouthW: number; cheekY: number; eyeR: number; pupilR: number }> = {
    blob:  { eyeY: 47, eyeDx: 13, mouthY: 62, mouthW: 8, cheekY: 60, eyeR: 5.8, pupilR: 2.2 },
    round: { eyeY: 50, eyeDx: 12, mouthY: 63, mouthW: 7, cheekY: 60, eyeR: 5.5, pupilR: 2.1 },
    ghost: { eyeY: 45, eyeDx: 12, mouthY: 59, mouthW: 7, cheekY: 56, eyeR: 5.8, pupilR: 2.2 },
    bean:  { eyeY: 46, eyeDx: 12, mouthY: 60, mouthW: 7, cheekY: 57, eyeR: 5.8, pupilR: 2.2 },
    robot: { eyeY: 47, eyeDx: 12, mouthY: 64, mouthW: 8, cheekY: 60, eyeR: 5.2, pupilR: 2.0 },
    cat:   { eyeY: 51, eyeDx: 12, mouthY: 65, mouthW: 6, cheekY: 62, eyeR: 5.5, pupilR: 2.0 },
    fox:   { eyeY: 51, eyeDx: 12, mouthY: 66, mouthW: 6, cheekY: 63, eyeR: 5.2, pupilR: 2.0 },
    bunny: { eyeY: 52, eyeDx: 11, mouthY: 64, mouthW: 5, cheekY: 61, eyeR: 5.5, pupilR: 2.1 },
    alien: { eyeY: 44, eyeDx: 15, mouthY: 60, mouthW: 7, cheekY: 56, eyeR: 7.0, pupilR: 2.8 },
  };
  const l = layout[char];
  const eyeLeftX = 50 - l.eyeDx;
  const eyeRightX = 50 + l.eyeDx;
  const half = l.mouthW / 2;

  return (
    <g>
      {/* mejillas sutiles (menos infantil) */}
      <ellipse cx={eyeLeftX}  cy={l.cheekY} rx="3.2" ry="1.8" fill={cheekColor} opacity="0.32" />
      <ellipse cx={eyeRightX} cy={l.cheekY} rx="3.2" ry="1.8" fill={cheekColor} opacity="0.32" />

      <Eye x={eyeLeftX}  y={l.eyeY} r={l.eyeR} pupilR={l.pupilR} closed={!!sleeping} winking={false} />
      <Eye x={eyeRightX} y={l.eyeY} r={l.eyeR} pupilR={l.pupilR} closed={!!sleeping} winking={!!winking} />

      {/* sonrisa discreta: arco corto */}
      <path d={`M${50 - half} ${l.mouthY} q${half} ${half * 0.55} ${l.mouthW} 0`}
        fill="none" stroke="#1a1a22" strokeWidth="1.9" strokeLinecap="round" />
    </g>
  );
}

function Eye({ x, y, r, pupilR, closed, winking }: {
  x: number; y: number; r: number; pupilR: number; closed?: boolean; winking?: boolean;
}) {
  if (closed || winking) {
    return (
      <path d={`M${x - r} ${y} q${r} ${r} ${r * 2} 0`}
        fill="none" stroke="#1a1a22" strokeWidth="2.4" strokeLinecap="round" />
    );
  }
  return (
    <g>
      <circle cx={x} cy={y} r={r} fill="#1a1a22" />
      <circle cx={x + pupilR * 0.3} cy={y - pupilR * 0.3} r={pupilR} fill="#fff" opacity="0.95" />
      <circle cx={x - pupilR * 0.5} cy={y + pupilR * 0.5} r={pupilR * 0.45} fill="#fff" opacity="0.55" />
    </g>
  );
}

function Accessory({ char, color }: { char: AvatarChar; color: string }) {
  const dark = mixToward(color, '#000', 0.55);
  switch (char) {
    case 'cat':
      return (
        <g>
          {/* bigotes */}
          <g stroke={dark} strokeWidth="1.3" strokeLinecap="round" opacity="0.65">
            <path d="M27 58 h12" />
            <path d="M27 62 h11" />
            <path d="M73 58 h-12" />
            <path d="M73 62 h-11" />
          </g>
          {/* naricita */}
          <circle cx="50" cy="58" r="1.8" fill="#1a1a22" />
        </g>
      );
    case 'fox':
      return (
        <g>
          <circle cx="50" cy="62" r="2" fill="#1a1a22" />
          <path d="M50 64 v3" stroke="#1a1a22" strokeWidth="1.4" strokeLinecap="round" />
        </g>
      );
    case 'bunny':
      return (
        <g>
          <path d="M48 60 q2 2 4 0" fill="#1a1a22" />
          {/* dientecitos */}
          <rect x="47" y="66" width="6" height="6" rx="1" fill="#fff" stroke="#1a1a22" strokeWidth="1.2" />
          <path d="M50 66 v6" stroke="#1a1a22" strokeWidth="1.2" />
        </g>
      );
    case 'robot':
      return (
        <g>
          {/* antena */}
          <path d="M50 8 v12" stroke={dark} strokeWidth="2" strokeLinecap="round" />
          <circle cx="50" cy="6" r="2.6" fill="#ff4d6d" />
          {/* tornillos */}
          <circle cx="28" cy="30" r="1.8" fill={dark} opacity="0.7" />
          <circle cx="72" cy="30" r="1.8" fill={dark} opacity="0.7" />
        </g>
      );
    case 'ghost':
      return (
        <g opacity="0.7">
          <circle cx="36" cy="80" r="2" fill="#fff" />
          <circle cx="50" cy="84" r="2.2" fill="#fff" />
          <circle cx="64" cy="80" r="2" fill="#fff" />
        </g>
      );
    case 'alien':
      return (
        <g>
          {/* antenita */}
          <path d="M50 10 v8" stroke={dark} strokeWidth="1.6" strokeLinecap="round" />
          <circle cx="50" cy="9" r="2.2" fill="#22d3a8" />
        </g>
      );
    default:
      return null;
  }
}

/** Mezcla dos colores hex en proporción 0..1 hacia `target`. */
function mixToward(base: string, target: string, t: number): string {
  const a = hexToRgb(base);
  const b = hexToRgb(target);
  const r = Math.round(a.r + (b.r - a.r) * t);
  const g = Math.round(a.g + (b.g - a.g) * t);
  const bl = Math.round(a.b + (b.b - a.b) * t);
  return `#${[r, g, bl].map((x) => x.toString(16).padStart(2, '0')).join('')}`;
}
function hexToRgb(hex: string) {
  const m = hex.replace('#', '');
  const f = m.length === 3
    ? m.split('').map((c) => c + c).join('')
    : m;
  const n = parseInt(f, 16);
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
}

// ====================================================================
// Iconos UI — mismos que antes
// ====================================================================
export type IconName =
  | 'back' | 'close' | 'check' | 'plus' | 'copy' | 'users'
  | 'play' | 'crown' | 'gear' | 'send' | 'eye' | 'lock'
  | 'vote' | 'chat' | 'arrow' | 'flag' | 'dice' | 'bulb'
  | 'calendar' | 'logout' | 'sparkles';

interface IconProps {
  name: IconName;
  size?: number | string;
  color?: string;
  stroke?: number;
}

export function Icon({ name, size = 22, color = 'currentColor', stroke = 2 }: IconProps) {
  const px = typeof size === 'number' ? `${size}px` : size;
  const p = { fill: 'none', stroke: color, strokeWidth: stroke, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const };
  const paths: Record<IconName, React.ReactNode> = {
    back:    <path d="M15 5 8 12l7 7" {...p} />,
    close:   <g {...p}><path d="M6 6l12 12M18 6 6 18" /></g>,
    check:   <path d="M5 12.5 10 17l9-10" {...p} />,
    plus:    <g {...p}><path d="M12 5v14M5 12h14" /></g>,
    copy:    <g {...p}><rect x="8" y="8" width="12" height="12" rx="2.5" /><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" /></g>,
    users:   <g {...p}><circle cx="9" cy="9" r="3.2"/><path d="M3.5 19c.6-3 3-4.5 5.5-4.5S14 16 14.5 19"/><path d="M16 7a3 3 0 0 1 0 6M17 14.5c2 .6 3.5 2 4 4.5"/></g>,
    play:    <path d="M8 5.5 18 12 8 18.5Z" fill={color} stroke={color} strokeWidth={stroke} strokeLinejoin="round" />,
    crown:   <path d="M4 8l3.5 4L12 6l4.5 6L20 8l-1.5 9h-13Z" {...p} />,
    gear:    <g {...p}><circle cx="12" cy="12" r="3"/><path d="M12 3v2.5M12 18.5V21M5 5l1.8 1.8M17.2 17.2 19 19M3 12h2.5M18.5 12H21M5 19l1.8-1.8M17.2 6.8 19 5"/></g>,
    send:    <path d="M4 12 20 5l-6 15-2.5-6.5L4 12Z" {...p} />,
    eye:     <g {...p}><path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z"/><circle cx="12" cy="12" r="2.6"/></g>,
    lock:    <g {...p}><rect x="5" y="10.5" width="14" height="9" rx="2.5"/><path d="M8 10.5V8a4 4 0 0 1 8 0v2.5"/></g>,
    vote:    <g {...p}><path d="M5 13l4 4 10-11"/><rect x="3" y="3" width="18" height="18" rx="4" opacity=".25"/></g>,
    chat:    <path d="M5 5h14a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H9l-4 3v-3H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1Z" {...p} />,
    arrow:   <path d="M5 12h14M13 6l6 6-6 6" {...p} />,
    flag:    <g {...p}><path d="M6 21V4M6 4h11l-2 4 2 4H6"/></g>,
    dice:    <g {...p}><rect x="4" y="4" width="16" height="16" rx="4"/><circle cx="9" cy="9" r="1.1" fill={color} stroke="none"/><circle cx="15" cy="15" r="1.1" fill={color} stroke="none"/><circle cx="15" cy="9" r="1.1" fill={color} stroke="none"/><circle cx="9" cy="15" r="1.1" fill={color} stroke="none"/></g>,
    bulb:    <g {...p}><path d="M9 17h6M10 20h4"/><path d="M12 3a6 6 0 0 1 4 10.5c-.8.7-1 1.2-1 2.5H9c0-1.3-.2-1.8-1-2.5A6 6 0 0 1 12 3Z"/></g>,
    calendar:<g {...p}><rect x="3.5" y="5.5" width="17" height="14" rx="2.5" /><path d="M3.5 10h17M8 3.5V7M16 3.5V7" /></g>,
    logout:  <g {...p}><path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3"/><path d="M10 8 6 12l4 4"/><path d="M6 12h10"/></g>,
    sparkles:<g {...p}><path d="M12 3v5M12 16v5M3 12h5M16 12h5M5.5 5.5l3 3M15.5 15.5l3 3M5.5 18.5l3-3M15.5 8.5l3-3"/></g>,
  };
  return (
    <svg viewBox="0 0 24 24" width={px} height={px} style={{ display: 'block', flex: 'none' }}>
      {paths[name] ?? null}
    </svg>
  );
}
