# Seguridad

## Identidad y sesión

- **Hash de contraseñas**: Argon2id con parámetros configurables (`ARGON2_*`).
  Cada hash lleva su sal propia + un *pepper* global cargado por env.
- **JWT**: HS256 con secretos separados para *access* y *refresh*.
  - Access: 15 min por defecto, no se persiste.
  - Refresh: 30 días, se almacena el SHA-256 (HMAC) del token y un `parent_id`.
- **Rotación de refresh**: cada `refresh` revoca el token usado y emite uno nuevo.
  Si vuelve a llegar un token ya revocado se considera *reuso* y se invalida toda
  la familia (todos los descendientes).
- **Dispositivos**: cada login crea o actualiza una fila en `devices`. El usuario
  puede ver y revocar sesiones por dispositivo desde `/me/devices`.

## Acceso a salas

- Públicas: cualquier usuario autenticado entra.
- Privadas `approval`: el miembro queda `pending` hasta que el owner apruebe.
- Privadas `pin`: validamos el PIN contra el hash en `rooms.pin_hash`.
- Si llega una petición sin token, el endpoint `POST /rooms/join` responde
  401 con un campo `redirect` apuntando al login conservando la URL destino.

## Apuestas y saldo

- El saldo vive en `users.balance`. Toda mutación pasa por `wallet_transactions`,
  que es **append-only** y guarda `balance_after`.
- `WalletRepo.ApplyTx` ejecuta `SELECT ... FOR UPDATE` antes de actualizar, lo
  que evita carreras incluso con muchas peticiones concurrentes.
- La apuesta de cada jugador se retiene al iniciar la ronda como `bet_hold`
  (delta negativo). Al finalizar:
  - Ganadores reciben `bet_win` proporcional a su aporte.
  - El % de la casa queda implícito (no se reembolsa al pot).
- La conversión de moneda usa siempre USD como pivote para reglas globales
  (mínimos/máximos), pero los movimientos se registran en la moneda del usuario.

## Transporte y red

- Todo el tráfico externo va por HTTPS terminado en Nginx (TLS 1.2/1.3).
- HSTS habilitado con `max-age` largo + `includeSubDomains`.
- Cabeceras de hardening añadidas en backend y Nginx:
  `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`,
  `Permissions-Policy`, `Content-Security-Policy`.
- WebSocket `wss://` sobre la misma TLS. El handshake comprueba el origen
  contra `CORS_ALLOWED_ORIGINS`.
- Postgres y Redis viven **sólo** en la red interna de Docker — no se publican
  puertos al host en producción.

## Rate limiting

Dos niveles:

- **Nginx**: `limit_req` por IP — `api_rl` (20 r/s) y `login_rl` (5 r/min).
- **Aplicación**: `IPLimiter` en memoria, configurable con `RATE_LIMIT_RPS` y
  `RATE_LIMIT_BURST`. Limpieza periódica del mapa para no acumular IPs muertas.

## Validación y errores

- Entrada serializada en DTOs con `go-playground/validator`. Lo que no pasa la
  validación nunca toca la capa de aplicación.
- Errores de dominio (`apperr.AppError`) llevan un `Code` que se mapea a status
  HTTP en `middleware.WriteError`. No filtramos detalles internos al cliente.

## Auditoría

`audit_log` está listo para registrar acciones sensibles (cambios de saldo,
aprobaciones, login, revocación de dispositivos). Conviene rellenarla desde los
casos de uso en un siguiente iteración.

## Riesgos conocidos y mitigaciones planeadas

| Riesgo                                  | Mitigación                                                  |
|-----------------------------------------|-------------------------------------------------------------|
| Colusión: 2 jugadores se chivan el rol  | Roles se mandan por WS *al usuario* — no se logean en texto |
| Bot que abre muchas conexiones WS       | Rate limit Nginx + máximo de conexiones por sala vía Hub    |
| Robo de refresh token                   | Rotación + detección de reuso revoca la familia entera      |
| Inyección SQL                           | Todo va por `pgx` con placeholders, nunca con concatenación |
| Subida de avatares maliciosos           | Validación MIME + tamaño (`MAX_AVATAR_SIZE_MB`)             |
| Volcado de datos                        | DB en red interna, sin puerto expuesto al host              |
| Replay de webhooks (pagos)              | Pendiente: firmar y verificar timestamp en gateway          |
