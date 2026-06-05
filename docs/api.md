# API — referencia rápida

Base: `https://localhost/api/v1`

Autenticación: `Authorization: Bearer <access_token>` o cookie `access_token`.

## Auth

| Método | Ruta                | Cuerpo                                   | Devuelve              |
|--------|---------------------|------------------------------------------|-----------------------|
| POST   | `/auth/register`    | `RegisterRequest`                        | `UserResponse`        |
| POST   | `/auth/login`       | `LoginRequest`                           | `TokenResponse`       |
| POST   | `/auth/refresh`     | `{ refresh_token }`                      | `TokenResponse`       |
| POST   | `/auth/logout`      | `{ refresh_token }`                      | 204                   |

`RegisterRequest`:
```json
{
  "name": "Jairo",
  "email": "jairo@example.com",
  "password": "min8chars",
  "birth_date": "2000-05-12",
  "country_code": "PE",
  "currency_code": "PEN",
  "avatar_url": "https://.../avatar.png"
}
```

## Usuario / dispositivos

| Método | Ruta              | Devuelve                       |
|--------|-------------------|--------------------------------|
| GET    | `/me`             | `UserResponse`                 |
| PATCH  | `/me`             | `UserResponse`                 |
| GET    | `/me/devices`     | `DeviceResponse[]`             |
| DELETE | `/me/devices/{id}`| 204                            |

## Categorías

| Método | Ruta           | Notas                                          |
|--------|----------------|------------------------------------------------|
| GET    | `/categories`  | Lista con subcategorías. Público.              |

## Salas

| Método | Ruta                                | Notas                                       |
|--------|-------------------------------------|---------------------------------------------|
| GET    | `/rooms`                            | Lista de salas públicas en lobby. Público.  |
| POST   | `/rooms`                            | Crea sala.                                  |
| GET    | `/rooms/{id}`                       | Detalle + miembros.                         |
| POST   | `/rooms/join`                       | Une al usuario; si no hay sesión → 401 + `redirect`. |
| POST   | `/rooms/{id}/approve`               | Owner aprueba/rechaza.                      |

`CreateRoomRequest`:
```json
{
  "name": "Mi sala",
  "max_players": 6,
  "impostors_count": 1,
  "hint_show_category": true,
  "hint_show_first_letter": false,
  "hint_show_letter_count": false,
  "visibility": "private",
  "private_mode": "pin",
  "pin": "1234",
  "is_betting": true,
  "bet_amount": 50,
  "bet_currency": "PEN",
  "category_ids": ["<uuid-categoría>"]
}
```

`JoinRoomRequest`:
```json
{ "code": "ABC123", "pin": "1234" }
```
o vía link de invitación:
```
POST /api/v1/rooms/join?token=<invite_link_token>
```

## Juego

| Método | Ruta                                                   | Notas                              |
|--------|--------------------------------------------------------|------------------------------------|
| POST   | `/rooms/{id}/start`                                    | Owner inicia ronda.                |
| POST   | `/rooms/{id}/rounds/{round_id}/voting`                 | Owner abre votación.               |
| POST   | `/rooms/{id}/vote`                                     | `{ round_id, target_id }`          |
| POST   | `/rooms/{id}/rounds/{round_id}/finish`                 | Owner cierra ronda y liquida apuestas. |

## Wallet

| Método | Ruta                       | Notas                                  |
|--------|----------------------------|----------------------------------------|
| GET    | `/wallet/transactions`     | Historial paginado.                    |
| POST   | `/wallet/deposit`          | Demo — en producción usar gateway.     |

## WebSocket

```
wss://localhost/api/v1/ws/rooms/{room_id}?access_token=<jwt>
```

Eventos emitidos por el server:

| `type`              | Cuándo                                                           |
|---------------------|------------------------------------------------------------------|
| `player_joined`     | Alguien entró a la sala                                          |
| `approval_pending`  | Alguien pidió unirse a sala con aprobación                       |
| `approved`          | El owner aprobó (mensaje privado al usuario)                     |
| `rejected`          | El owner rechazó (mensaje privado al usuario)                    |
| `round_started`     | La ronda inició                                                  |
| `role_assigned`     | **Privado**: rol + palabra/pista al usuario destinatario         |
| `voting_started`    | Se abrió la votación                                             |
| `vote_cast`         | Un jugador votó                                                  |
| `round_finished`    | Resultados + pagos                                               |

El cliente **no** envía mensajes por el WS; las acciones de juego van por REST
para mantener una sola superficie de validación y autorización.
