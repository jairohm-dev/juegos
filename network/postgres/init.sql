-- Inicialización del clúster: roles, timezone y extensiones de servidor.
-- Las migraciones de aplicación viven en backend/migrations y se aplican por /app/migrate.

ALTER SYSTEM SET timezone TO 'UTC';
ALTER SYSTEM SET log_min_duration_statement TO 250;
ALTER SYSTEM SET log_connections TO on;
ALTER SYSTEM SET log_disconnections TO on;

-- Extensiones requeridas globalmente.
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "citext";
