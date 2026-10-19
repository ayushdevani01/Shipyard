package stream

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Per-write deadline: slow/hung WS clients fail WriteJSON and are dropped by
// the hub flush path so pending stays ring/byte-bounded (not unbounded).
const wsWriteWait = time.Second

// Writer sends encoded events to a subscriber. Tests use fakes; production uses WSWriter.
type Writer interface {
	WriteJSON(v any) error
	Close() error
}

// WSWriter adapts a gorilla/websocket connection to Writer.
// All writes (JSON events and control frames) are serialized — gorilla/websocket
// does not allow concurrent writes.
type WSWriter struct {
	Conn *websocket.Conn
	mu   sync.Mutex
}

func NewWSWriter(conn *websocket.Conn) *WSWriter {
	return &WSWriter{Conn: conn}
}

func (w *WSWriter) WriteJSON(v any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.Conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return w.Conn.WriteJSON(v)
}

// Ping sends a WebSocket ping control frame (keepalive).
func (w *WSWriter) Ping() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	deadline := time.Now().Add(wsWriteWait)
	return w.Conn.WriteControl(websocket.PingMessage, nil, deadline)
}

func (w *WSWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Conn.Close()
}
