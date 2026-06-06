/**
 * Catálogo central de juegos de la plataforma Inka Games.
 *
 * Cada entrada describe un juego con metadatos UI (nombre, descripción,
 * colores, icono representativo) y un flag `available` que controla si está
 * activo o se muestra como "Próximamente".
 *
 * Al agregar un nuevo juego:
 *   1. Crear su carpeta en `src/games/<id>/` con su propio routing y páginas.
 *   2. Agregar entrada aquí con `available: true` y `route: '/games/<id>'`.
 *   3. Registrar las rutas en `src/router/router.tsx`.
 *
 * El gallery (`/`) lee de aquí para mostrar las cards. Mantén `iconChar`
 * referenciando un Avatar válido para que no haga falta importar SVGs.
 */

import type { IconName } from '@/components/Avatar';

export interface GameEntry {
  id: string;
  /** Mostrado en la card y en la intro del juego. */
  name: string;
  /** Una línea descriptiva — qué es el juego, sin spoiler. */
  tagline: string;
  /** Texto un poco más largo para detalles, "X-Y jugadores", etc. */
  description: string;
  /** Personaje del Avatar a usar como ícono de la card. */
  iconChar: 'cat' | 'ghost' | 'robot' | 'bean' | 'fox' | 'alien' | 'bunny' | 'blob' | 'round';
  /** Hex para el "bg" del avatar (fondo de la cápsula). */
  bg: string;
  /** Hex para el color del avatar (figura encima del bg). */
  color: string;
  /** Hex de acento para el chip / botón de la card. */
  accent: string;
  /** Icono UI para mostrar en el header del catálogo. */
  badgeIcon: IconName;
  /** Imagen de fondo de la card (path relativo servido como estático). */
  coverImage: string;
  minPlayers: number;
  maxPlayers: number;
  /** Si false, la card se muestra como "Próximamente" y no navega. */
  available: boolean;
  /** Ruta principal del juego (donde se va al hacer click cuando available). */
  route?: string;
}

export const GAMES: GameEntry[] = [
  {
    id: 'impostor',
    name: 'Impostor',
    tagline: 'Todos saben la palabra… menos uno',
    description: 'Da pistas, encuentra al mentiroso y vótalo antes de que gane.',
    iconChar: 'ghost',
    bg:       '#22d3a8',
    color:    '#04221a',
    accent:   '#22d3a8',
    badgeIcon:'eye',
    coverImage: '/imgs/games/impostor.svg',
    minPlayers: 3,
    maxPlayers: 25,
    available: true,
    route:    '/games/impostor',
  },
  {
    id: 'tutti-frutti',
    name: 'Tutti Frutti',
    tagline: 'STOP! Una letra, mil palabras',
    description: 'Categorías, una letra y a escribir antes de que alguien grite STOP.',
    iconChar: 'cat',
    bg:       '#ffb020',
    color:    '#3d2200',
    accent:   '#ffb020',
    badgeIcon:'bulb',
    coverImage: '/imgs/games/tutti-frutti.svg',
    minPlayers: 3,
    maxPlayers: 12,
    available: true,
    route:    '/games/tutti-frutti',
  },
  {
    id: 'pictionary',
    name: 'Dibuja y adivina',
    tagline: 'Tú dibujas, ellos adivinan',
    description: 'Un jugador dibuja una palabra y el resto trata de acertarla antes que el tiempo.',
    iconChar: 'fox',
    bg:       '#ff6b6b',
    color:    '#ffe8d0',
    accent:   '#ff6b6b',
    badgeIcon:'send',
    coverImage: '/imgs/games/pictionary.svg',
    minPlayers: 3,
    maxPlayers: 12,
    available: false,
  },
  {
    id: 'ahorcado',
    name: 'Ahorcado peruano',
    tagline: 'Adivina la palabra letra por letra',
    description: 'Casillas vacías, pocas oportunidades y mucha intuición.',
    iconChar: 'alien',
    bg:       '#845ef7',
    color:    '#d0bfff',
    accent:   '#845ef7',
    badgeIcon:'lock',
    coverImage: '/imgs/games/ahorcado.svg',
    minPlayers: 1,
    maxPlayers: 8,
    available: false,
  },
];

/** Buscador rápido por id, undefined si no existe. */
export const getGame = (id: string): GameEntry | undefined =>
  GAMES.find((g) => g.id === id);
