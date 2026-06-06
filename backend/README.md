# Backend

Servicio en Go con Clean Architecture. Ver [`/docs`](../docs) para el detalle.

## Comandos útiles (con Go instalado)

```bash
go run ./cmd/server      # API
go run ./cmd/migrate     # aplica .up.sql de ./migrations
go run ./cmd/seed        # carga categorías y palabras de ejemplo
```

Si no quieres instalar Go, usa los scripts en `network/scripts/up.sh` — todo
corre en Docker.

## Estructura

```
cmd/
  server/    → API HTTP + WS
  migrate/   → runner de migraciones
  seed/      → seed de categorías/palabras
internal/
  config/         carga de env
  domain/         entidades + interfaces
  application/    casos de uso
  infrastructure/ postgres, http, ws, security, currency
  platform/       logger, errors, validator, random
migrations/  *.up.sql / *.down.sql
```

## Convenciones

- IDs UUID v4.
- Timestamps en UTC (`TIMESTAMPTZ`).
- Dinero en `NUMERIC(14,2)`. La aplicación lo trata como `float64` sólo en transporte.
- Errores de dominio devueltos como `*apperr.AppError` con código semántico.
