# Juego del Impostor

Plataforma multijugador en tiempo real con sistema de apuestas, autenticación
robusta y reglas de negocio formales.

## Estructura del repositorio

```
juegoImpostor/
├── backend/        Servicio en Go (API REST + WebSocket)
├── frontend/       App cliente (queda para la siguiente fase)
├── network/        Docker Compose, Nginx, scripts de operación
├── docs/           Diseño, seguridad, API
└── README.md
```

## Stack

| Capa             | Tecnología                                                  |
|------------------|-------------------------------------------------------------|
| API              | Go 1.22 + chi (REST) + gorilla/websocket (tiempo real)      |
| Base de datos    | PostgreSQL 16                                                |
| Caché / pub-sub  | Redis 7                                                      |
| Reverse proxy    | Nginx con TLS y rate limit                                   |
| Auth             | JWT (access + refresh con rotación) + Argon2id              |
| Contenedores     | Docker Compose                                               |

## Modos de ejecución

Hay dos formas, elige según lo que necesites:

### A) Modo desarrollo (recomendado mientras codeas)

**Sólo Postgres en Docker** — backend y frontend corren en tu máquina con Go y Node.

```bash
cd network/scripts
./dev-up.sh             # levanta Postgres, corre migraciones, seed y muestra credenciales
```

Luego, en dos terminales:

```bash
# Terminal 1 — backend
cd backend
go run ./cmd/server
```
```bash
# Terminal 2 — frontend (usa pnpm)
cd frontend
pnpm install   # solo la primera vez
pnpm dev
```

Abre **http://localhost:5173** y listo.

Para detener Postgres: `./dev-down.sh` (o `./dev-down.sh --purge` para borrar la DB).

### B) Modo producción local (todo en Docker + Nginx + TLS)

```bash
cd network/scripts
./up.sh            # construye, levanta postgres+redis+backend+nginx con TLS autofirmado
```

Acceso en `https://localhost/api/v1/...` y `wss://localhost/api/v1/ws/...`.

### Otros scripts

```bash
./down.sh            # detiene los contenedores (mantiene datos)
./down.sh --purge    # ⚠ borra también los volúmenes
./logs.sh backend    # sigue logs
./psql.sh            # abre psql contra la base
./migrate.sh         # aplica migraciones nuevas sin tocar el resto
```

## Reglas de negocio implementadas

- **Jugadores**: mínimo 3, máximo 25 por sala.
- **Impostores**: 1 por defecto. Para permitir 2 impostores la sala debe
  tener mínimo 6 jugadores.
- **Asignación aleatoria** de impostores con `crypto/rand` (Fisher-Yates).
- **Pistas del impostor** configurables: categoría, primera letra, número de letras.
- **Salas privadas**: por aprobación (default) o por PIN.
- **Apuestas** opcionales: 10 a 1000 USD equivalente. La casa retiene un % configurable.
- **Conversión de moneda** según la moneda del usuario (PEN, USD, EUR, MXN, COP, …).
- **Votación**: el impostor pierde cuando recibe **estrictamente más** del 50 % de votos
  del electorado (`votes >= floor(N/2) + 1`).
- **Pagos**: se reparten proporcional al aporte de cada ganador, descontando el % de la casa.
- **Acceso a sala sin sesión**: la API devuelve 401 con un `redirect` al login
  preservando la URL destino — el frontend la usa para redirigir tras login.

## Documentación adicional

- [`docs/architecture.md`](docs/architecture.md) — diagrama y decisiones.
- [`docs/security.md`](docs/security.md) — modelo de amenazas y mitigaciones.
- [`docs/api.md`](docs/api.md) — referencia rápida de endpoints.

## Para desarrollar el backend localmente sin Docker

```bash
cd backend
cp .env.example .env   # rellena los secretos
go run ./cmd/migrate   # corre las migraciones
go run ./cmd/seed      # carga categorías y palabras de ejemplo
go run ./cmd/server    # levanta el servidor
```
