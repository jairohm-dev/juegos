# Arquitectura

## Visión general

```
┌──────────────┐  HTTPS/WSS  ┌────────────┐  HTTP   ┌────────────┐
│   Frontend   │ ──────────► │   Nginx    │ ──────► │   Backend  │
│  (Vue/React) │             │ (reverse   │         │   (Go API) │
│              │ ◄────────── │  proxy +TLS)│ ◄────── │            │
└──────────────┘             └────────────┘         └─────┬──────┘
                                                          │
                                          ┌───────────────┼──────────────┐
                                          ▼               ▼              ▼
                                   ┌────────────┐  ┌────────────┐ ┌────────────┐
                                   │ PostgreSQL │  │   Redis    │ │  Storage   │
                                   │   16       │  │   7        │ │ (uploads)  │
                                   └────────────┘  └────────────┘ └────────────┘
```

## Capas del backend (Clean Architecture)

```
backend/internal/
├── domain/          Entidades + interfaces de repositorio (puerto)
│   ├── user/
│   ├── device/
│   ├── category/
│   ├── word/
│   ├── room/
│   ├── game/
│   ├── wallet/
│   └── shared/
├── application/     Casos de uso. Orquestan dominio + infra (sin frameworks)
│   ├── auth/        registro, login, refresh con rotación
│   ├── user/        perfil, dispositivos
│   ├── category/
│   ├── room/        creación, unirse, aprobar, PIN
│   ├── game/        ronda, asignar impostores, votar, liquidar apuestas
│   └── wallet/      historial, depósitos (demo)
├── infrastructure/  Adaptadores concretos (postgres, http, ws, security)
└── platform/        Utilidades transversales (logger, errores, validator, random)
```

**Regla de dependencias**: `infrastructure` → `application` → `domain`. El dominio no
importa nada de infra.

## Datos: tablas principales

| Tabla                | Propósito                                                   |
|----------------------|-------------------------------------------------------------|
| `users`              | Identidad, moneda, saldo, perfil                            |
| `devices`            | Historial de dispositivos por usuario                       |
| `refresh_tokens`     | Tokens persistidos (hash + parent_id para detectar reuso)   |
| `categories`         | Categorías con `image_url` (fondo en el frontend)           |
| `subcategories`      | Agrupación interna de palabras                              |
| `words`              | Palabras, `first_letter` y `letter_count` pre-calculados    |
| `rooms`              | Salas con su configuración completa                         |
| `room_categories`    | Categorías permitidas por sala                              |
| `room_members`       | Estado de cada miembro (`pending`/`approved`/`playing`/...) |
| `rounds`             | Una fila por ronda jugada                                   |
| `round_assignments`  | Rol (`crew`/`impostor`) de cada jugador en una ronda        |
| `round_votes`        | Votos                                                       |
| `bets`               | Apuesta por jugador en cada ronda                           |
| `wallet_transactions`| Ledger inmutable de saldo (con `balance_after`)             |
| `audit_log`          | Auditoría de acciones sensibles                             |

## Flujo de una partida

1. `POST /api/v1/rooms` — el owner crea la sala y recibe `code` + `invite_link`.
2. Los jugadores entran con `POST /api/v1/rooms/join` (`code` o `token`).
   - Si la sala es privada `pin`: validamos el PIN.
   - Si es `approval`: el miembro queda `pending` y el owner aprueba con
     `POST /api/v1/rooms/{id}/approve`.
   - Si hay apuesta: validamos saldo suficiente.
3. Cada jugador abre el WebSocket `/api/v1/ws/rooms/{id}` con su access token.
4. `POST /api/v1/rooms/{id}/start` — el owner inicia la ronda.
   - Elegimos palabra al azar entre las categorías permitidas.
   - Asignamos impostores aleatoriamente.
   - Si hay apuesta, ejecutamos `wallet_tx (bet_hold)` por cada jugador.
   - Emitimos `round_started` al canal y, en privado a cada usuario, `role_assigned`
     con su rol y pista.
5. `POST /api/v1/rooms/{id}/rounds/{round_id}/voting` abre la votación.
6. Los jugadores votan con `POST /api/v1/rooms/{id}/vote`.
7. `POST /api/v1/rooms/{id}/rounds/{round_id}/finish` cierra la ronda:
   - Si algún impostor recibió `> 50 %` → la tripulación gana.
   - Si no → ganan los impostores.
   - Calculamos pago: pot − fee_de_casa, repartido proporcionalmente.

## Tiempo real

El `Hub` (ver `internal/infrastructure/ws/hub.go`) agrupa conexiones por `roomID`.
Cada `Event` opcional puede llevar `to` para entregar a un único usuario (útil
para enviar el rol al impostor sin filtrarlo al resto).

Para escalado horizontal:
- Cada instancia mantiene su propio Hub local.
- Para que un broadcast llegue a clientes conectados a otra instancia se
  publica en Redis un canal `room:<id>` (TODO en `internal/infrastructure/ws/redis.go`
  cuando hagan falta múltiples réplicas).

## Concurrencia y dinero

Toda operación de saldo pasa por `WalletRepo.ApplyTx`, que:
1. Inicia transacción.
2. Lee `users.balance` con `FOR UPDATE`.
3. Aplica el delta y rechaza si quedaría negativo.
4. Inserta una fila inmutable en `wallet_transactions` con `balance_after`.

Esto garantiza que el ledger es la fuente de verdad y que los saldos nunca
quedan inconsistentes ante peticiones concurrentes.
