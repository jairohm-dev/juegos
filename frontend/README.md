# Frontend — Juego del Impostor

React 18 + TypeScript + Vite. Cliente para la API en Go.

## Arrancar

Este proyecto usa **pnpm** exclusivamente.

```bash
cd frontend
pnpm install   # solo la primera vez
pnpm dev
```

Scripts disponibles:

| Comando            | Descripción                                |
|--------------------|--------------------------------------------|
| `pnpm dev`         | Servidor de desarrollo (Vite) en `:5173`   |
| `pnpm build`       | Build de producción a `dist/`              |
| `pnpm preview`     | Previsualiza el build de producción         |
| `pnpm typecheck`   | Sólo verifica TypeScript (sin emitir)       |

> Si por error corres `npm install`, el script `preinstall` aborta con un mensaje pidiéndote usar `pnpm`.

Abre http://localhost:5173. El dev server proxea `/api/*` (incluido WebSocket)
al backend en `http://localhost:8080`, así que no necesitas configurar CORS aparte.

## Estructura

```
src/
├── api/         cliente fetch, tipos, endpoints, WebSocket
├── components/  AppShell (topbar + outlet)
├── pages/       Login, Register, Home, CreateRoom, Room, Join, Profile
├── router/      React Router con guard que preserva la URL destino
├── state/       Zustand: tokens + user persistidos en localStorage
└── styles/      CSS (dark theme)
```

## Flujo "unirse sin sesión"

1. Usuario abre `/r/ABC123` o `/join?token=...` sin sesión.
2. El guard redirige a `/login?next=<url-destino>`.
3. Tras login/registro, se navega a `next` automáticamente.
4. La página `JoinPage` intenta unirse y muestra el PIN si la sala lo pide.

## Notas

- El cliente intenta auto-refresh del token cuando recibe 401.
- El WebSocket se reconecta con backoff exponencial.
- El UI valida las reglas de negocio (3–25 jugadores, 2 impostores requieren ≥6)
  para feedback inmediato; la validación real está en el backend.
