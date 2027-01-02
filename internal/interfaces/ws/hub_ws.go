/*
   telax-hub
   internal/interfaces/ws/hub_ws.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package ws multiplexes bidirectional worker node links (/api/v1/ws/node) and client streams (/api/v1/ws/client).
package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/shezw/telax-manager/internal/application/hub"
	"github.com/shezw/telax-proto/protocol"
	proto_ws "github.com/shezw/telax-proto/ws"
)

// Multiplexer implements hub.NodeDispatcher and manages active WebSocket connections.
type Multiplexer struct {
	svc     *hub.Service
	mu      sync.RWMutex
	nodes   map[string]*proto_ws.Conn
	clients map[*proto_ws.Conn]struct{}
}

// NewMultiplexer constructs a WebSocket hub multiplexer and binds it as svc's live dispatcher.
func NewMultiplexer(svc *hub.Service) *Multiplexer {
	m := &Multiplexer{
		svc:     svc,
		nodes:   make(map[string]*proto_ws.Conn),
		clients: make(map[*proto_ws.Conn]struct{}),
	}
	svc.SetDispatcher(m)
	return m
}

// DispatchJob pushes an assigned job over the target node's active WebSocket connection.
func (m *Multiplexer) DispatchJob(nodeID string, job protocol.JobRecord) bool {
	m.mu.RLock()
	conn, ok := m.nodes[nodeID]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	return writeEvent(conn, protocol.WSHubJobAssign, job) == nil
}

// SendControl pushes an administrative action (free_vram, install_pack, toggle_seeding) to a worker node.
func (m *Multiplexer) SendControl(nodeID string, ctrl protocol.NodeControlPayload) bool {
	m.mu.RLock()
	conn, ok := m.nodes[nodeID]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	return writeEvent(conn, protocol.WSHubNodeControl, ctrl) == nil
}

// BroadcastEvent pushes a real-time studio update to all connected workbench clients.
func (m *Multiplexer) BroadcastEvent(eventType string, payload any) {
	m.mu.RLock()
	list := make([]*proto_ws.Conn, 0, len(m.clients))
	for c := range m.clients {
		list = append(list, c)
	}
	m.mu.RUnlock()

	for _, c := range list {
		if err := writeEvent(c, eventType, payload); err != nil {
			m.mu.Lock()
			delete(m.clients, c)
			m.mu.Unlock()
			_ = c.Close()
		}
	}
}

// HandleNodeWS upgrades /api/v1/ws/node and processes worker heartbeats, telemetry, and job completion events.
func (m *Multiplexer) HandleNodeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := proto_ws.Upgrade(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var boundNodeID string
	defer func() {
		_ = conn.Close()
		if boundNodeID != "" {
			m.mu.Lock()
			if m.nodes[boundNodeID] == conn {
				delete(m.nodes, boundNodeID)
			}
			m.mu.Unlock()
			m.svc.MarkNodeOffline(context.Background(), boundNodeID)
		}
	}()

	for {
		var frame protocol.WSFrame
		if err := conn.ReadJSON(&frame); err != nil {
			return
		}
		ctx := context.Background()
		switch frame.Type {
		case protocol.WSNodeHello, protocol.WSNodeTelemetry:
			var reg protocol.NodeRegistration
			if json.Unmarshal(frame.Data, &reg) == nil && reg.NodeID != "" {
				if boundNodeID == "" {
					boundNodeID = reg.NodeID
					m.mu.Lock()
					m.nodes[boundNodeID] = conn
					m.mu.Unlock()
				}
				_, _ = m.svc.HeartbeatNode(ctx, reg)
			}
		case protocol.WSNodeJobProgress:
			var p protocol.JobProgressPayload
			if json.Unmarshal(frame.Data, &p) == nil {
				_ = m.svc.ReportJobProgress(ctx, p)
			}
		case protocol.WSNodeJobComplete:
			var done protocol.JobCompletePayload
			if json.Unmarshal(frame.Data, &done) == nil {
				_, _ = m.svc.CompleteJob(ctx, done)
			}
		case protocol.WSNodeJobFailed:
			var fail protocol.JobFailedPayload
			if json.Unmarshal(frame.Data, &fail) == nil {
				_ = m.svc.FailJob(ctx, fail)
			}
		}
	}
}

// HandleClientWS upgrades /api/v1/ws/client for real-time collaborative studio notifications.
func (m *Multiplexer) HandleClientWS(w http.ResponseWriter, r *http.Request) {
	conn, err := proto_ws.Upgrade(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.clients[conn] = struct{}{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.clients, conn)
		m.mu.Unlock()
		_ = conn.Close()
	}()

	for {
		var discard protocol.WSFrame
		if err := conn.ReadJSON(&discard); err != nil {
			return
		}
	}
}

func writeEvent(conn *proto_ws.Conn, eventType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return conn.WriteJSON(protocol.WSFrame{
		Type: eventType,
		TS:   time.Now().UTC().UnixMilli(),
		Data: raw,
	})
}
