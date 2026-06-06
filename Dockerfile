# syntax=docker/dockerfile:1.7
# ============================================================================
# Imagen única para Inka Games — backend Go + frontend estático servido por
# el mismo binario:
#   /api/*        → handlers REST
#   /api/v1/ws/*  → WebSocket
#   /*            → frontend (con SPA fallback a index.html)
#
# Dos modos de build, controlados por el build-arg PREBUILT:
#
#   docker build .                          # PREBUILT=1 (default)
#       Asume artefactos ya compilados en el repo:
#         - frontend/dist/                 (pnpm build)
#         - backend/bin/{server,migrate,seed}  (go build)
#       El Dockerfile sólo los copia → build casi instantáneo.
#       Pensado para CI que sube el proyecto a git con artefactos versionados.
#
#   docker build --build-arg PREBUILT=0 .   # build-from-source
#       Compila todo dentro de la imagen (lento, no necesita prebuilt).
#       Útil cuando no quieres versionar dist/bin o no confías en lo que hay.
#
# Para preparar los artefactos prebuilt (en mac/linux, **antes** del docker build):
#
#   (cd frontend && pnpm install --frozen-lockfile && pnpm build)
#   (cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
#       go build -trimpath -ldflags="-s -w" -o bin/server  ./cmd/server  && \
#       go build -trimpath -ldflags="-s -w" -o bin/migrate ./cmd/migrate && \
#       go build -trimpath -ldflags="-s -w" -o bin/seed    ./cmd/seed)
#
#   Nota: en Apple Silicon FIJAS GOOS=linux GOARCH=amd64 (o arm64) según la
#   plataforma donde corra el container final. El binario es nativo.
# ============================================================================

# ARG global — controla qué stage final usar.
# Debe ir ANTES del primer FROM para ser global en todo el Dockerfile.
ARG PREBUILT=1

# ---------- Frontend prebuilt: sólo copia dist/ del repo ----------
FROM alpine:3.20 AS fe-1
WORKDIR /fe
COPY frontend/dist ./dist

# ---------- Frontend build-from-source: pnpm install + pnpm build ----------
FROM node:20-alpine AS fe-0
WORKDIR /fe
RUN corepack enable && corepack prepare pnpm@10.28.0 --activate
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/.npmrc ./
RUN pnpm install --frozen-lockfile
COPY frontend/. .
RUN pnpm build

# ---------- Backend prebuilt: sólo copia bin/ del repo ----------
FROM alpine:3.20 AS be-1
WORKDIR /be
COPY backend/bin/server  ./server
COPY backend/bin/migrate ./migrate
COPY backend/bin/seed    ./seed

# ---------- Backend build-from-source: go build ----------
FROM golang:1.22-alpine AS be-0
WORKDIR /src
RUN apk add --no-cache git
COPY backend/go.mod backend/go.sum* ./
RUN go mod download
COPY backend/. .
ENV CGO_ENABLED=0 GOOS=linux
RUN go build -trimpath -ldflags="-s -w" -o /be/server  ./cmd/server  && \
    go build -trimpath -ldflags="-s -w" -o /be/migrate ./cmd/migrate && \
    go build -trimpath -ldflags="-s -w" -o /be/seed    ./cmd/seed

# ---------- Selección de stage según PREBUILT ----------
# El ARG global resuelve `fe-${PREBUILT}` → fe-0/fe-1 en tiempo de parseo.
# Funciona porque compose ahora declara `build:` SÓLO en `backend` (no en
# migrate) → un único target → sin la condición de carrera de buildkit que
# antes confundía esta resolución.
FROM fe-${PREBUILT} AS fe-final
FROM be-${PREBUILT} AS be-final

# ---------- Runtime ----------
# distroless/static-debian12 ya trae ca-certificates y tzdata.
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
WORKDIR /app
COPY --from=be-final /be/server   /app/server
COPY --from=be-final /be/migrate  /app/migrate
COPY --from=be-final /be/seed     /app/seed
COPY backend/migrations           /app/migrations
COPY --from=fe-final /fe/dist     /app/frontend-dist
ENV FRONTEND_DIST_DIR=/app/frontend-dist
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/server"]
