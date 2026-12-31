/*
   telax-hub
   internal/interfaces/http/handler.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package http exposes TelaX Hub REST endpoints with unified request tracing and error envelopes.
package http

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"strings"

	"github.com/shezw/telax-hub/internal/application/hub"
	"github.com/shezw/telax-hub/internal/infrastructure/persistence"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

// Gateway wraps the Hub application service behind a standard net/http Handler.
type Gateway struct {
	svc *hub.Service
	mux *http.ServeMux
}

// NewGateway constructs a REST gateway with all v1 routes registered.
func NewGateway(svc *hub.Service) *Gateway {
	g := &Gateway{
		svc: svc,
		mux: http.NewServeMux(),
	}
	g.mux.HandleFunc("/api/v1/health", g.handleHealth)
	g.mux.HandleFunc("/api/v1/invites", g.handleInvites)
	g.mux.HandleFunc("/api/v1/pairing/exchange", g.handlePairExchange)
	g.mux.HandleFunc("/api/v1/nodes", g.handleNodes)
	g.mux.HandleFunc("/api/v1/nodes/heartbeat", g.handleNodeHeartbeat)
	g.mux.HandleFunc("/api/v1/p2p/announce", g.handleBlobAnnounce)
	g.mux.HandleFunc("/api/v1/p2p/locate/", g.handleBlobLocate)
	g.mux.HandleFunc("/api/v1/jobs", g.handleJobs)
	return g
}

// ServeHTTP applies CORS, request-ID propagation, and dispatches routes.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
	if reqID == "" {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		reqID = "req_" + hex.EncodeToString(b)
	}
	w.Header().Set("X-Request-ID", reqID)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	g.mux.ServeHTTP(w, r)
}

func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	osName, archName := platform.NormalizeGoRuntime(runtime.GOOS, runtime.GOARCH)
	writeOK(w, r, map[string]any{
		"service":       "telax-hub",
		"os":            osName,
		"arch":          archName,
		"postgres_mode": persistence.ResolveProvisionMode(persistence.ProvisionAuto),
	})
}

type createInviteDTO struct {
	Role      string   `json:"role"`
	Endpoints []string `json:"endpoints"`
	MaxUses   int      `json:"max_uses"`
}

func (g *Gateway) handleInvites(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var dto createInviteDTO
	_ = json.NewDecoder(r.Body).Decode(&dto)
	role := platform.ComponentRole(strings.TrimSpace(dto.Role))
	if role == "" {
		role = platform.RoleNode
	}
	bundle, err := g.svc.CreateInvite(r.Context(), role, dto.Endpoints, dto.MaxUses)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeOK(w, r, bundle)
}

func (g *Gateway) handlePairExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var req protocol.PairExchangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, r, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	resp, err := g.svc.ExchangeInvite(r.Context(), req)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeOK(w, r, resp)
}

func (g *Gateway) handleNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "GET required"))
		return
	}
	nodes, err := g.svc.ListNodes(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeOK(w, r, nodes)
}

func (g *Gateway) handleNodeHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var reg protocol.NodeRegistration
	if err := json.NewDecoder(r.Body).Decode(&reg); err != nil {
		writeErr(w, r, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	node, err := g.svc.HeartbeatNode(r.Context(), reg)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeOK(w, r, node)
}

func (g *Gateway) handleBlobAnnounce(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var req protocol.BlobAnnounceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, r, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	if err := g.svc.AnnounceBlob(r.Context(), req); err != nil {
		writeErr(w, r, err)
		return
	}
	writeOK(w, r, map[string]any{"announced": req.Manifest.BlobSHA256})
}

func (g *Gateway) handleBlobLocate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "GET required"))
		return
	}
	sha := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/p2p/locate/"))
	res, err := g.svc.LocateBlob(r.Context(), sha)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeOK(w, r, res)
}

func (g *Gateway) handleJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jobs, err := g.svc.ListJobs(r.Context())
		if err != nil {
			writeErr(w, r, err)
			return
		}
		writeOK(w, r, jobs)
	case http.MethodPost:
		var req protocol.JobSubmitRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, r, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		rec, err := g.svc.SubmitJob(r.Context(), req)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		writeOK(w, r, rec)
	default:
		writeErr(w, r, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func writeOK(w http.ResponseWriter, r *http.Request, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(errs.Envelope{
		Code:      errs.CodeOK,
		Msg:       "ok",
		RequestID: w.Header().Get("X-Request-ID"),
		Data:      data,
	})
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *errs.AppError
	code := errs.CodeInternal
	msg := err.Error()
	status := http.StatusInternalServerError

	if errors.As(err, &appErr) {
		code = appErr.Code
		msg = appErr.Message
		switch code {
		case errs.CodeInvalidArgument, errs.CodeRangeInvalid:
			status = http.StatusBadRequest
		case errs.CodeUnauthorized, errs.CodePairingExpired:
			status = http.StatusUnauthorized
		case errs.CodeForbidden, errs.CodePairingLocked:
			status = http.StatusForbidden
		case errs.CodeNotFound:
			status = http.StatusNotFound
		case errs.CodeConflict, errs.CodeNoCapableNode:
			status = http.StatusConflict
		case errs.CodeRateLimited:
			status = http.StatusTooManyRequests
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errs.Envelope{
		Code:      code,
		Msg:       msg,
		RequestID: w.Header().Get("X-Request-ID"),
	})
}
