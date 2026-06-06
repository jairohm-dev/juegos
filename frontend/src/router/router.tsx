import { createBrowserRouter, Navigate, Outlet, useLocation } from 'react-router-dom';
import { useEffect, useRef, useState } from 'react';
import { useAuthStore } from '@/state/auth';
import { me as meApi, auth as authApi } from '@/api/endpoints';
import { AppShell } from '@/components/AppShell';
import { WelcomePage } from '@/pages/WelcomePage';
import { LoginPage } from '@/pages/LoginPage';
import { RegisterPage } from '@/pages/RegisterPage';
import { HomePage as ImpostorHomePage } from '@/pages/HomePage';
import { GamesGalleryPage } from '@/pages/GamesGalleryPage';
import { CreateRoomPage } from '@/pages/CreateRoomPage';
import { RoomPage } from '@/pages/RoomPage';
import { JoinPage } from '@/pages/JoinPage';
import { ProfilePage } from '@/pages/ProfilePage';
import { TuttiHomePage } from '@/pages/tutti/TuttiHomePage';
import { TuttiCreatePage } from '@/pages/tutti/TuttiCreatePage';
import { TuttiRoomPage } from '@/pages/tutti/TuttiRoomPage';

function Protected() {
  const isAuth = useAuthStore((s) => s.isAuthenticated());
  const user = useAuthStore((s) => s.user);
  const setUser = useAuthStore((s) => s.setUser);
  const setTokens = useAuthStore((s) => s.setTokens);
  const clear = useAuthStore((s) => s.clear);
  const loc = useLocation();

  // Estado: "comprobando" sesión al boot. Si el access expiró pero hay
  // refresh, intentamos un refresh proactivo. Esto evita que un F5 te mande
  // al login si tu refresh sigue vivo.
  const [checking, setChecking] = useState(() => {
    const s = useAuthStore.getState();
    if (!s.refreshToken) return false; // no hay sesión que checkear
    const accessExp = s.accessExpiresAt ? new Date(s.accessExpiresAt).getTime() : 0;
    return accessExp <= Date.now(); // access expirado o ausente → toca refresh
  });

  // En React strict mode (dev), useEffect corre 2 veces en mount. Si arrancamos
  // 2 refresh requests, la primera consume el refresh token (single-use con
  // rotation) y la segunda falla → nos echa al login. El ref garantiza que la
  // operación corra SOLO una vez por montaje real del componente.
  const refreshStartedRef = useRef(false);

  useEffect(() => {
    if (!checking) return;
    if (refreshStartedRef.current) return;
    refreshStartedRef.current = true;

    const s = useAuthStore.getState();
    if (!s.refreshToken) { setChecking(false); return; }

    (async () => {
      try {
        const tokens = await authApi.refresh(s.refreshToken!);
        setTokens(tokens);
      } catch {
        clear();
      } finally {
        setChecking(false);
      }
    })();
  }, [checking, setTokens, clear]);

  // Hidrata el user una vez tengamos access válido.
  useEffect(() => {
    if (!checking && isAuth && !user) {
      meApi.get().then(setUser).catch(() => clear());
    }
  }, [checking, isAuth, user, setUser, clear]);

  if (checking) {
    return (
      <div className="screen pad" style={{ justifyContent: 'center', textAlign: 'center' }}>
        <p className="dim">Recuperando sesión…</p>
      </div>
    );
  }

  if (!isAuth) {
    const next = encodeURIComponent(loc.pathname + loc.search);
    return <Navigate to={`/login?next=${next}`} replace />;
  }
  return <Outlet />;
}

function PublicRedirect() {
  const isAuth = useAuthStore((s) => s.isAuthenticated());
  if (isAuth) return <Navigate to="/" replace />;
  return <Navigate to="/welcome" replace />;
}

export const router = createBrowserRouter([
  {
    element: <AppShell />,
    children: [
      { path: '/welcome',  element: <WelcomePage /> },
      { path: '/login',    element: <LoginPage /> },
      { path: '/register', element: <RegisterPage /> },
      { path: '/join',     element: <JoinPage /> },          // ?token=... | ?code=...
      { path: '/r/:code',  element: <JoinPage /> },

      { element: <Protected />, children: [
        // Plataforma — catálogo de juegos.
        { path: '/',                element: <GamesGalleryPage /> },
        { path: '/profile',         element: <ProfilePage /> },

        // Juego: Impostor.
        { path: '/games/impostor',           element: <ImpostorHomePage /> },
        { path: '/games/impostor/rooms/new', element: <CreateRoomPage /> },
        { path: '/games/impostor/rooms/:id', element: <RoomPage /> },

        // Juego: Tutti Frutti.
        { path: '/games/tutti-frutti',           element: <TuttiHomePage /> },
        { path: '/games/tutti-frutti/rooms/new', element: <TuttiCreatePage /> },
        { path: '/games/tutti-frutti/rooms/:id', element: <TuttiRoomPage /> },

        // --- Aliases legacy: las URLs antiguas siguen funcionando para
        // que los invite links y bookmarks no se rompan. Apuntan a las
        // mismas pages. Cuando agreguemos más juegos, recomendaríamos
        // usar siempre las rutas /games/impostor/*.
        { path: '/rooms/new',       element: <CreateRoomPage /> },
        { path: '/rooms/:id',       element: <RoomPage /> },
      ]},

      { path: '*', element: <PublicRedirect /> },
    ],
  },
]);
