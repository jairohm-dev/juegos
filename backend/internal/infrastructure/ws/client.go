package ws

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"juegoimpostor.local/backend/internal/domain/shared"
	"juegoimpostor.local/backend/internal/infrastructure/security"
)

const (
	writeWait      = 10 * time.Second
	// pongWait corto → detectamos rápido (≤20s) cuando un cliente se
	// desconecta sin avisar. pingPeriod debe ser menor que pongWait.
	pongWait       = 20 * time.Second
	pingPeriod     = 15 * time.Second
	maxMessageSize = 4 * 1024 // 4KB por mensaje entrante
	sendBuffer     = 32
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  2048,
	WriteBufferSize: 2048,
	CheckOrigin:     nil, // se inyecta desde fuera con SetOriginChecker
}

// SetOriginChecker decide qué orígenes pueden abrir un WebSocket.
//
// Acepta una conexión cuando:
//   1. El Origin coincide exactamente con uno configurado en CORS_ALLOWED_ORIGINS
//      (caso clásico: dev local con localhost:5173 + 8080).
//   2. O el host del Origin coincide con el Host de la request (same-origin).
//      Esto es lo que permite que el WS funcione SIN configurar el dominio
//      uno por uno cuando frontend + backend se sirven desde el mismo binario
//      (caso producción, ngrok, custom domain, etc).
//   3. Si "*" está en allowed, se acepta cualquier Origin (sólo recomendado en
//      dev). Cualquier otra ausencia de Origin es legítima (no-browser clients):
//      se acepta también.
//
// Esto resuelve el caso clásico de pruebas con ngrok / túneles: la app sirve
// frontend y backend desde el mismo dominio, así que same-origin nunca es
// peligroso (un atacante en otro dominio no podría haber cargado nuestro JS).
func SetOriginChecker(allowed []string) {
	allowedSet := map[string]struct{}{}
	allowAny := false
	for _, a := range allowed {
		if a == "*" {
			allowAny = true
		}
		allowedSet[a] = struct{}{}
	}

	upgrader.CheckOrigin = func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			// Cliente no-navegador (curl, tests, apps nativas): no envían Origin.
			// No hay riesgo CSRF aquí — sólo es relevante si un navegador podría
			// abrir esto en background. Aceptamos.
			return true
		}
		if allowAny {
			return true
		}
		// 1) Match exacto contra la lista.
		if _, ok := allowedSet[origin]; ok {
			return true
		}
		// 2) Same-origin: Origin.host == Request.Host. Considera el caso de
		//    proxies que preservan Host (ngrok, Cloudflare Tunnel, Nginx con
		//    `proxy_set_header Host`, etc).
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		reqHost := r.Host
		// Quita el puerto explícito sólo si igual no aparece en el Origin.
		// Importante: si Origin es "https://foo" y Host es "foo:443" (raro),
		// hostsEqual los normaliza.
		return hostsEqual(u.Host, reqHost) ||
			hostsEqual(stripDefaultPort(u.Host, u.Scheme), reqHost)
	}
}

func hostsEqual(a, b string) bool { return strings.EqualFold(a, b) }

func stripDefaultPort(host, scheme string) string {
	switch scheme {
	case "http":
		return strings.TrimSuffix(host, ":80")
	case "https":
		return strings.TrimSuffix(host, ":443")
	}
	return host
}

type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	userID shared.ID
	roomID shared.ID
	ctx    context.Context
	cancel context.CancelFunc
}

// Serve upgradea la conexión y procesa el ciclo de vida. Esta función
// bloquea hasta que el cliente se desconecta.
func Serve(hub *Hub, jwtMgr *security.JWTManager, w http.ResponseWriter, r *http.Request, roomID shared.ID) error {
	token := r.URL.Query().Get("access_token")
	if token == "" {
		slog.Warn("ws reject: missing token", "origin", r.Header.Get("Origin"), "host", r.Host, "remote", r.RemoteAddr)
		w.Header().Set("X-WS-Reject", "missing-token")
		http.Error(w, "missing token", http.StatusUnauthorized)
		return errors.New("missing token")
	}
	claims, err := jwtMgr.Parse(security.TokenAccess, token)
	if err != nil {
		slog.Warn("ws reject: invalid token", "err", err.Error(), "origin", r.Header.Get("Origin"), "host", r.Host)
		w.Header().Set("X-WS-Reject", "invalid-token")
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return err
	}
	userID, err := shared.ParseID(claims.UserID)
	if err != nil {
		slog.Warn("ws reject: bad subject", "err", err.Error())
		w.Header().Set("X-WS-Reject", "bad-subject")
		http.Error(w, "invalid subject", http.StatusUnauthorized)
		return err
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		// Gorilla ya escribió el response (típicamente 403 si CheckOrigin
		// devolvió false). Log para que el dev sepa por qué.
		slog.Warn("ws upgrade failed", "err", err.Error(),
			"origin", r.Header.Get("Origin"), "host", r.Host, "user", userID)
		return err
	}
	ctx, cancel := context.WithCancel(r.Context())
	c := &Client{
		hub: hub, conn: conn, userID: userID, roomID: roomID,
		send: make(chan []byte, sendBuffer), ctx: ctx, cancel: cancel,
	}
	hub.join(c)
	go c.writeLoop()
	c.readLoop()
	return nil
}

func (c *Client) Close() error {
	c.cancel()
	c.hub.leave(c)
	close(c.send)
	return c.conn.Close()
}

func (c *Client) readLoop() {
	defer c.Close()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		// Por seguridad, los mensajes del cliente no se reenvían al hub aquí.
		// Las acciones de juego deben ir por endpoints HTTP autenticados.
	}
}

func (c *Client) writeLoop() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case <-c.ctx.Done():
			return
		}
	}
}
