import { Outlet, useLocation } from 'react-router-dom';

/**
 * AppShell envuelve el contenido en un "device frame" centrado para las
 * páginas de juego. Para las páginas de autenticación (welcome/login/register)
 * en pantallas medianas+ usa modo full-screen para que el diseño respire y
 * podamos meter elementos visuales más ricos (gradientes, avatares 3D).
 */
const AUTH_PATHS = new Set(['/welcome', '/login', '/register']);

export function AppShell() {
  const loc = useLocation();
  const isAuth = AUTH_PATHS.has(loc.pathname);
  return (
    <div className={'shell' + (isAuth ? ' shell-auth' : '')}>
      <div className={'device' + (isAuth ? ' device-auth' : '')}>
        <Outlet />
      </div>
    </div>
  );
}
