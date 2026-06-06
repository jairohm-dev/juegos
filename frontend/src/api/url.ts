/**
 * Convierte un path relativo del backend (ej. "/join?token=ABC") en una URL
 * absoluta usando el origin actual del navegador (ej. "https://impostor.app").
 *
 * El backend SIEMPRE devuelve paths relativos para que la app sea portable:
 * puedes desplegar en cualquier dominio sin recompilar — el frontend detecta
 * el host real con `window.location.origin`.
 *
 * Si recibe una URL ya absoluta (http:// o https://), la devuelve tal cual.
 * Si recibe una cadena vacía o nula, devuelve cadena vacía.
 */
export function absoluteUrl(pathOrUrl: string | undefined | null): string {
  if (!pathOrUrl) return '';
  if (/^https?:\/\//i.test(pathOrUrl)) return pathOrUrl;
  const path = pathOrUrl.startsWith('/') ? pathOrUrl : `/${pathOrUrl}`;
  return window.location.origin + path;
}

/**
 * Decodifica un valor `next` que vino como query param y, si es un path
 * relativo, lo devuelve tal cual. Si por algún motivo viene una URL absoluta
 * apuntando a otro origen, la rechaza (devuelve "/") para evitar open-redirect.
 */
export function safeNextPath(next: string | undefined | null): string {
  if (!next) return '/';
  const decoded = decodeURIComponent(next);
  // Sólo aceptamos paths relativos que empiecen con "/" (no "//", ese es protocol-relative)
  if (decoded.startsWith('/') && !decoded.startsWith('//')) return decoded;
  return '/';
}
