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

// Package http exposes TelaX Hub REST, RBAC, WebSocket, and 4-tier HTTP 206 Range media gateway endpoints.
package http

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/shezw/telax-hub/internal/application/hub"
	"github.com/shezw/telax-hub/internal/infrastructure/persistence"
	hubws "github.com/shezw/telax-hub/internal/interfaces/ws"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/autostart"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

// Gateway wraps the Hub application service, WS multiplexer, and optional static UI directory.
type Gateway struct {
	svc        *hub.Service
	wsMux      *hubws.Multiplexer
	mux        *http.ServeMux
	httpClient *http.Client
	dataDir    string
}

// NewGateway constructs a REST + WS + 4-Tier Media Range gateway with all v1 routes registered.
func NewGateway(svc *hub.Service, wsMux *hubws.Multiplexer, staticUIDir string, dataDirs ...string) *Gateway {
	dataDir := ""
	if len(dataDirs) > 0 {
		dataDir = dataDirs[0]
	}
	g := &Gateway{
		svc:        svc,
		wsMux:      wsMux,
		mux:        http.NewServeMux(),
		httpClient: &http.Client{Timeout: 120 * time.Second},
		dataDir:    dataDir,
	}

	// Health, System Autostart, Auth & RBAC Projects
	g.mux.HandleFunc("/api/v1/health", g.handleHealth)
	g.mux.HandleFunc("/api/v1/system/autostart", g.handleAutostart)
	g.mux.HandleFunc("/api/v1/auth/login", g.handleLogin)
	g.mux.HandleFunc("/api/v1/auth/users", g.handleUsers)
	g.mux.HandleFunc("/api/v1/projects", g.handleProjects)

	// Pairing, Fleet & Capability Packs
	g.mux.HandleFunc("/api/v1/invites", g.handleInvites)
	g.mux.HandleFunc("/api/v1/pairing/exchange", g.handlePairExchange)
	g.mux.HandleFunc("/api/v1/nodes", g.handleNodes)
	g.mux.HandleFunc("/api/v1/nodes/heartbeat", g.handleNodeHeartbeat)
	g.mux.HandleFunc("/api/v1/nodes/control", g.handleNodeControl)
	g.mux.HandleFunc("/api/v1/packs", g.handlePacks)

	// CAS, P2P Tracker & Zero-Disk HTTP 206 Range Media Gateway
	g.mux.HandleFunc("/api/v1/blobs/check", g.handleBlobsCheck)
	g.mux.HandleFunc("/api/v1/p2p/announce", g.handleBlobAnnounce)
	g.mux.HandleFunc("/api/v1/p2p/locate/", g.handleBlobLocate)
	g.mux.HandleFunc("/api/v1/media/", g.handleMediaStream)
	g.mux.HandleFunc("/dl/", g.handleDownloadMirror)

	// Assets, Jobs, Sharded Batches, ABCD Review & LLM Chat
	g.mux.HandleFunc("/api/v1/assets", g.handleAssets)
	g.mux.HandleFunc("/api/v1/assets/favorite", g.handleAssetFavorite)
	g.mux.HandleFunc("/api/v1/jobs", g.handleJobs)
	g.mux.HandleFunc("/api/v1/batches", g.handleBatches)
	g.mux.HandleFunc("/api/v1/pipelines", g.handlePipelines)
	g.mux.HandleFunc("/api/v1/pipelines/items", g.handlePipelineItems)
	g.mux.HandleFunc("/api/v1/pipelines/grade", g.handlePipelineGrade)
	g.mux.HandleFunc("/api/v1/pipelines/export", g.handlePipelineExport)
	g.mux.HandleFunc("/api/v1/chats", g.handleChats)
	g.mux.HandleFunc("/api/v1/chats/messages", g.handleChatMessages)

	// Bidirectional WebSocket Endpoints
	if wsMux != nil {
		g.mux.HandleFunc("/api/v1/ws/node", wsMux.HandleNodeWS)
		g.mux.HandleFunc("/api/v1/ws/client", wsMux.HandleClientWS)
	}

	// Dedicated Graphical Server Console (/console) + Embedded Full Studio Workbench (/)
	g.mux.HandleFunc("/console", g.handleHubConsole)
	if staticUIDir != "" {
		g.mux.Handle("/", http.FileServer(http.Dir(staticUIDir)))
	} else if subFS, err := fs.Sub(embeddedStudioUI, "webui"); err == nil {
		g.mux.Handle("/", http.FileServer(http.FS(subFS)))
	}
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
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, Range")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length, X-Request-ID")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	g.mux.ServeHTTP(w, r)
}

func (g *Gateway) callerClaims(r *http.Request) auth.SessionClaims {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(hdr, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
		if c, err := g.svc.Signer().VerifySession(tok, time.Now().UTC()); err == nil {
			return c
		}
	}
	if roleParam := strings.TrimSpace(r.Header.Get("X-Studio-Role")); roleParam != "" {
		return auth.SessionClaims{Subject: "usr_" + roleParam, Username: roleParam, Role: protocol.StudioRole(roleParam)}
	}
	return auth.SessionClaims{Subject: "usr_owner", Username: "owner", Role: protocol.StudioRoleOwner}
}

func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	osName, archName := platform.NormalizeGoRuntime(runtime.GOOS, runtime.GOARCH)
	hubName, endpoints := g.svc.HubMeta()
	writeOK(w, map[string]any{
		"service":       "telax-hub",
		"hub_name":      hubName,
		"endpoints":     endpoints,
		"pid":           os.Getpid(),
		"data_dir":      g.dataDir,
		"os":            osName,
		"arch":          archName,
		"postgres_mode": persistence.ResolveProvisionMode(persistence.ProvisionAuto),
	})
}

func (g *Gateway) handleHubConsole(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, hubConsoleHTML)
}

func (g *Gateway) handleAutostart(w http.ResponseWriter, r *http.Request) {
	mgr, err := autostart.DefaultManager()
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeInternal, "init autostart manager", err))
		return
	}
	switch r.Method {
	case http.MethodGet:
		st, err := mgr.Query("hub")
		if err != nil {
			writeErr(w, errs.Wrap(errs.CodeInternal, "query autostart", err))
			return
		}
		writeOK(w, st)
	case http.MethodPost:
		var dto struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
			writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		var st autostart.Status
		if dto.Enabled {
			st, err = mgr.Enable(autostart.Spec{
				ID:          "hub",
				DisplayName: "TelaX Hub Server",
				Args:        []string{"serve", "--headless"},
				WorkDir:     g.dataDir,
			})
		} else {
			st, err = mgr.Disable("hub")
		}
		if err != nil {
			writeErr(w, errs.Wrap(errs.CodeInternal, "update autostart", err))
			return
		}
		writeOK(w, st)
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var body struct {
		Username string `json:"username"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	res, err := g.svc.Login(r.Context(), body.Username)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

func (g *Gateway) handleUsers(w http.ResponseWriter, r *http.Request) {
	users, err := g.svc.ListUsers(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, users)
}

func (g *Gateway) handleProjects(w http.ResponseWriter, r *http.Request) {
	claims := g.callerClaims(r)
	switch r.Method {
	case http.MethodGet:
		projs, err := g.svc.ListProjects(r.Context(), claims.Subject, claims.Role)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, projs)
	case http.MethodPost:
		var dto struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&dto)
		p, err := g.svc.CreateProject(r.Context(), claims.Subject, claims.Role, dto.Slug, dto.Name)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, p)
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handleInvites(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var dto struct {
		Role       string   `json:"role"`
		Endpoints  []string `json:"endpoints"`
		MaxUses    int      `json:"max_uses"`
		TTLSeconds int64    `json:"ttl_seconds"`
	}
	_ = json.NewDecoder(r.Body).Decode(&dto)
	role := platform.ComponentRole(strings.TrimSpace(dto.Role))
	if role == "" {
		role = platform.RoleNode
	}
	var ttl time.Duration
	if dto.TTLSeconds > 0 {
		ttl = time.Duration(dto.TTLSeconds) * time.Second
	}
	bundle, err := g.svc.CreateInviteWithTTL(r.Context(), role, dto.Endpoints, dto.MaxUses, ttl)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, bundle)
}

func (g *Gateway) handlePairExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var req protocol.PairExchangeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	resp, err := g.svc.ExchangeInvite(r.Context(), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, resp)
}

func (g *Gateway) handleNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := g.svc.ListNodes(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, nodes)
}

func (g *Gateway) handleNodeHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var reg protocol.NodeRegistration
	if err := json.NewDecoder(r.Body).Decode(&reg); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	node, err := g.svc.HeartbeatNode(r.Context(), reg)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, node)
}

func (g *Gateway) handleNodeControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	claims := g.callerClaims(r)
	if !auth.Can(claims.Role, auth.ActionManageNodes) && claims.Role != protocol.StudioRoleDirector {
		writeErr(w, errs.New(errs.CodeForbidden, "insufficient role permission for node control"))
		return
	}
	var ctrl protocol.NodeControlPayload
	if err := json.NewDecoder(r.Body).Decode(&ctrl); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	if err := g.svc.ControlNode(r.Context(), ctrl); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"dispatched": true})
}

func (g *Gateway) handlePacks(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, protocol.StandardCapabilityPacks())
}

func (g *Gateway) handleBlobsCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var req protocol.BlobCheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	res, err := g.svc.CheckBlobs(r.Context(), req.Digests)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

func (g *Gateway) handleBlobAnnounce(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var req protocol.BlobAnnounceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	if err := g.svc.AnnounceBlob(r.Context(), req); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"announced": req.Manifest.BlobSHA256})
}

func (g *Gateway) handleBlobLocate(w http.ResponseWriter, r *http.Request) {
	sha := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/p2p/locate/"))
	res, err := g.svc.LocateBlob(r.Context(), sha)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

// handleDownloadMirror serves cached installer artifacts over LAN (/dl/<artifact>) or redirects to the canonical GitHub Release.
func (g *Gateway) handleDownloadMirror(w http.ResponseWriter, r *http.Request) {
	art := filepath.Base(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/dl/")))
	if art == "" || art == "." || art == "/" || (!strings.HasPrefix(art, "telax-hub-") && !strings.HasPrefix(art, "telax-node-") && !strings.HasPrefix(art, "telax-client-")) {
		http.Error(w, "invalid TelaX installer artifact name", http.StatusBadRequest)
		return
	}
	candidates := []string{
		filepath.Join("dist", art),
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".telax", "dl", art))
	}
	for _, localPath := range candidates {
		if st, err := os.Stat(localPath); err == nil && !st.IsDir() && st.Size() > 0 {
			w.Header().Set("Content-Disposition", `attachment; filename="`+art+`"`)
			http.ServeFile(w, r, localPath)
			return
		}
	}
	target := "https://github.com/shezw/telax/releases/latest/download/" + art
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}

// handleMediaStream serves L2 WebP derivatives and L3 faststart HTTP 206 Range streams via zero-disk peer relay or signed direct redirect.
func (g *Gateway) handleMediaStream(w http.ResponseWriter, r *http.Request) {
	sha := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/media/"))
	loc, err := g.svc.LocateBlob(r.Context(), sha)
	if err != nil || len(loc.Peers) == 0 {
		http.Error(w, "media blob unavailable in studio P2P swarm", http.StatusNotFound)
		return
	}
	best := loc.Peers[0]
	targetURL := strings.TrimRight(best.P2PEndpoint, "/") + "/p2p/blobs/" + sha

	if r.URL.Query().Get("direct") == "1" {
		http.Redirect(w, r, targetURL+"?token="+best.ReadToken, http.StatusTemporaryRedirect)
		return
	}

	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		upReq.Header.Set("Range", rng)
	}
	if best.ReadToken != "" {
		upReq.Header.Set("Authorization", "Bearer "+best.ReadToken)
	}
	resp, err := g.httpClient.Do(upReq)
	if err != nil {
		http.Error(w, "upstream peer unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(loc.LogicalName)))
	if ct == "" {
		ct = resp.Header.Get("Content-Type")
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	for _, hk := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "ETag"} {
		if hv := resp.Header.Get(hk); hv != "" {
			w.Header().Set(hk, hv)
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.WriteHeader(resp.StatusCode)
	buf := make([]byte, 64*1024)
	_, _ = io.CopyBuffer(w, resp.Body, buf)
}

func (g *Gateway) handleAssets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := g.svc.ListAssets(r.Context(), r.URL.Query().Get("project_id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, list)
	case http.MethodPost:
		var a protocol.AssetRecord
		if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
			writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		saved, err := g.svc.RegisterExternalAsset(r.Context(), a)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, saved)
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handleAssetFavorite(w http.ResponseWriter, r *http.Request) {
	var dto struct {
		AssetID  string `json:"asset_id"`
		Favorite bool   `json:"favorite"`
	}
	_ = json.NewDecoder(r.Body).Decode(&dto)
	if err := g.svc.SetAssetFavorite(r.Context(), dto.AssetID, dto.Favorite); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"asset_id": dto.AssetID, "favorite": dto.Favorite})
}

func (g *Gateway) handleJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jobs, err := g.svc.ListJobs(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, jobs)
	case http.MethodPost:
		var req protocol.JobSubmitRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		rec, err := g.svc.SubmitJob(r.Context(), req)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, rec)
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handleBatches(w http.ResponseWriter, r *http.Request) {
	claims := g.callerClaims(r)
	switch r.Method {
	case http.MethodGet:
		list, err := g.svc.ListBatches(r.Context(), r.URL.Query().Get("project_id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, list)
	case http.MethodPost:
		var req protocol.BatchCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		b, err := g.svc.SubmitShardedBatch(r.Context(), claims.Role, req)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, b)
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handlePipelines(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := g.svc.ListReviewPipelines(r.Context(), r.URL.Query().Get("project_id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, list)
	case http.MethodPost:
		var dto struct {
			ProjectID   string   `json:"project_id"`
			Name        string   `json:"name"`
			Description string   `json:"description"`
			AssetIDs    []string `json:"asset_ids"`
		}
		_ = json.NewDecoder(r.Body).Decode(&dto)
		p, items, err := g.svc.CreateReviewPipeline(r.Context(), dto.ProjectID, dto.Name, dto.Description, dto.AssetIDs)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, map[string]any{"pipeline": p, "items": items})
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handlePipelineItems(w http.ResponseWriter, r *http.Request) {
	items, err := g.svc.GetReviewPipelineItems(r.Context(), r.URL.Query().Get("pipeline_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, items)
}

func (g *Gateway) handlePipelineGrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	claims := g.callerClaims(r)
	itemID := r.URL.Query().Get("item_id")
	var req protocol.GradeShotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	updated, err := g.svc.GradeReviewShot(r.Context(), claims.Role, itemID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, updated)
}

func (g *Gateway) handlePipelineExport(w http.ResponseWriter, r *http.Request) {
	rep, err := g.svc.ExportReviewAgentReport(r.Context(), r.URL.Query().Get("pipeline_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"markdown": rep})
}

func (g *Gateway) handleChats(w http.ResponseWriter, r *http.Request) {
	list, err := g.svc.ListChatConversations(r.Context(), r.URL.Query().Get("project_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, list)
}

func (g *Gateway) handleChatMessages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		msgs, err := g.svc.ListChatMessages(r.Context(), r.URL.Query().Get("conversation_id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, msgs)
	case http.MethodPost:
		var dto struct {
			ProjectID      string `json:"project_id"`
			ConversationID string `json:"conversation_id"`
			Title          string `json:"title"`
			Content        string `json:"content"`
		}
		_ = json.NewDecoder(r.Body).Decode(&dto)
		conv, msgs, err := g.svc.SendChatMessage(r.Context(), dto.ProjectID, dto.ConversationID, dto.Title, dto.Content)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, map[string]any{"conversation": conv, "messages": msgs})
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func writeOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(errs.Envelope{
		Code:      errs.CodeOK,
		Msg:       "ok",
		RequestID: w.Header().Get("X-Request-ID"),
		Data:      data,
	})
}

func writeErr(w http.ResponseWriter, err error) {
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
