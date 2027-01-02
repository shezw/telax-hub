/*
   telax-manager
   internal/interfaces/http/handler.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package http exposes TelaX Manager IAM/ACL, 30-day Auth, Node Fleet, WebSocket, and P2P HTTP 206 Range gateway endpoints.
package http

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/shezw/telax-manager/internal/application/hub"
	"github.com/shezw/telax-manager/internal/infrastructure/persistence"
	hubws "github.com/shezw/telax-manager/internal/interfaces/ws"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/autostart"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

// Gateway wraps the Manager application service, WS multiplexer, and dedicated Manager Admin Console UI.
type Gateway struct {
	svc        *hub.Service
	wsMux      *hubws.Multiplexer
	mux        *http.ServeMux
	httpClient *http.Client
	dataDir    string
}

// NewGateway constructs a REST + IAM/ACL + WS + 4-Tier Media Range gateway with all v2 routes registered.
func NewGateway(svc *hub.Service, wsMux *hubws.Multiplexer, _ string, dataDirs ...string) *Gateway {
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

	// Health & OS Boot Autostart
	g.mux.HandleFunc("/api/v1/health", g.handleHealth)
	g.mux.HandleFunc("/api/v1/system/autostart", g.handleAutostart)

	// Account Registration, Login, 30-Day Keep-Alive & Automatic Sliding Renewal
	g.mux.HandleFunc("/api/v1/auth/policy", g.handlePublicAuthPolicy)
	g.mux.HandleFunc("/api/v1/auth/register", g.handleAuthRegister)
	g.mux.HandleFunc("/api/v1/auth/login", g.handleAuthLogin)
	g.mux.HandleFunc("/api/v1/auth/renew", g.handleAuthRenew)
	g.mux.HandleFunc("/api/v1/auth/logout", g.handleAuthLogout)
	g.mux.HandleFunc("/api/v1/auth/me", g.handleAuthMe)
	g.mux.HandleFunc("/api/v1/auth/users", g.handleUsersList)

	// Admin IAM (Multi-Identity Accounts, Permissions, Sessions & Policy)
	g.mux.HandleFunc("/api/v1/admin/users", g.handleAdminUsers)
	g.mux.HandleFunc("/api/v1/admin/policy", g.handleAdminPolicy)
	g.mux.HandleFunc("/api/v1/admin/sessions", g.handleAdminSessions)

	// Public Shared Resources, Per-User Manual ACLs & Node Ceiling Proxy
	g.mux.HandleFunc("/api/v1/resources", g.handleResources)
	g.mux.HandleFunc("/api/v1/admin/resources/acl", g.handleAdminResourceACL)
	g.mux.HandleFunc("/api/v1/resources/download", g.handleResourceDownload)
	g.mux.HandleFunc("/api/v1/resources/upload", g.handleResourceUpload)
	g.mux.HandleFunc("/api/v1/resources/files", g.handleResourceDeleteFile)

	// Projects, Pairing, Compute Fleet & Capability Packs
	g.mux.HandleFunc("/api/v1/projects", g.handleProjects)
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

	if wsMux != nil {
		g.mux.HandleFunc("/api/v1/ws/node", wsMux.HandleNodeWS)
		g.mux.HandleFunc("/api/v1/ws/client", wsMux.HandleClientWS)
	}

	// Dedicated TelaX Manager Control Plane UI (strictly separated from Client Creation Workbench!)
	g.mux.HandleFunc("/console", g.handleManagerConsole)
	g.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		g.handleManagerConsole(w, r)
	})
	return g
}

// ServeHTTP applies CORS, sliding renewal header exposure, request-ID propagation, and route dispatch.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
	if reqID == "" {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		reqID = "req_" + hex.EncodeToString(b)
	}
	w.Header().Set("X-Request-ID", reqID)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, X-TelaX-Local-Console, Range")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length, X-Request-ID, X-TelaX-Renewed-Token, X-TelaX-Session-Expires")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	g.mux.ServeHTTP(w, r)
}

func extractRawToken(r *http.Request) string {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(hdr, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func isLoopbackAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// requireCaller authenticates Bearer session tokens (performing automatic 30-day sliding renewal) or local 127.0.0.1 Manager console access.
func (g *Gateway) requireCaller(w http.ResponseWriter, r *http.Request) (protocol.UserRecord, auth.SessionClaims, error) {
	tok := extractRawToken(r)
	if tok != "" {
		now := time.Now().UTC()
		claims, err := g.svc.Signer().VerifySession(tok, now)
		if err != nil {
			return protocol.UserRecord{}, auth.SessionClaims{}, err
		}
		u, err := g.svc.ResolveCaller(r.Context(), claims)
		if err != nil {
			return protocol.UserRecord{}, auth.SessionClaims{}, err
		}
		if renewedTok, exp, ok := g.svc.MaybeSlidingRenew(r.Context(), tok, claims); ok {
			w.Header().Set("X-TelaX-Renewed-Token", renewedTok)
			w.Header().Set("X-TelaX-Session-Expires", exp.Format(time.RFC3339))
		}
		return u, claims, nil
	}
	if r.Header.Get("X-TelaX-Local-Console") == "1" && isLoopbackAddr(r.RemoteAddr) {
		admin := g.svc.LocalConsoleAdmin(r.Context())
		return admin, auth.SessionClaims{Subject: admin.ID, Username: admin.Username, Roles: admin.EffectiveRoles()}, nil
	}
	return protocol.UserRecord{}, auth.SessionClaims{}, errs.New(errs.CodeUnauthorized, "未登录或 30 天会话已过期，请先登录 TelaX 账户")
}

func (g *Gateway) handleHealth(w http.ResponseWriter, _ *http.Request) {
	osName, archName := platform.NormalizeGoRuntime(runtime.GOOS, runtime.GOARCH)
	mgrName, endpoints := g.svc.HubMeta()
	writeOK(w, map[string]any{
		"service":       "telax-manager",
		"manager_name":  mgrName,
		"hub_name":      mgrName,
		"endpoints":     endpoints,
		"pid":           os.Getpid(),
		"data_dir":      g.dataDir,
		"os":            osName,
		"arch":          archName,
		"postgres_mode": persistence.ResolveProvisionMode(persistence.ProvisionAuto),
	})
}

func (g *Gateway) handleManagerConsole(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, managerUIHTML)
}

func (g *Gateway) handleAutostart(w http.ResponseWriter, r *http.Request) {
	mgr, err := autostart.DefaultManager()
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeInternal, "init autostart manager", err))
		return
	}
	switch r.Method {
	case http.MethodGet:
		st, err := mgr.Query("manager")
		if err != nil {
			writeErr(w, errs.Wrap(errs.CodeInternal, "query autostart", err))
			return
		}
		writeOK(w, st)
	case http.MethodPost:
		caller, _, err := g.requireCaller(w, r)
		if err != nil {
			writeErr(w, err)
			return
		}
		if !auth.UserCan(caller, auth.ActionManageNodes) && !auth.UserCan(caller, auth.ActionManageUsers) {
			writeErr(w, errs.New(errs.CodeForbidden, "仅管理员或算力运维身份可修改开机自启服务"))
			return
		}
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
				ID:          "manager",
				DisplayName: "TelaX Manager Server",
				Args:        []string{"serve", "--headless"},
				WorkDir:     g.dataDir,
			})
		} else {
			st, err = mgr.Disable("manager")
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

func (g *Gateway) handleProjects(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		projs, err := g.svc.ListProjectsForCaller(r.Context(), caller)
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
		p, err := g.svc.CreateProjectForCaller(r.Context(), caller, dto.Slug, dto.Name)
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
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !auth.UserCan(caller, auth.ActionManageNodes) && !auth.UserCan(caller, auth.ActionManageUsers) {
		writeErr(w, errs.NewWithDetail(
			errs.CodeForbidden,
			"权限不足：仅管理员或算力运维身份可签发设备配对与成员邀请口令",
			map[string]any{"required_action": string(auth.ActionManageNodes), "user_roles": caller.EffectiveRoles()},
		))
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
	if _, _, err := g.requireCaller(w, r); err != nil {
		writeErr(w, err)
		return
	}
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
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !auth.UserCan(caller, auth.ActionManageNodes) && !auth.CanAny(caller.EffectiveRoles(), auth.ActionLockFinalA) {
		writeErr(w, errs.NewWithDetail(
			errs.CodeForbidden,
			"权限不足：当前账户无权执行节点显存释放或能力包控制 (需 nodes:manage 权限)",
			map[string]any{"required_action": string(auth.ActionManageNodes), "user_roles": caller.EffectiveRoles()},
		))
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

func (g *Gateway) handleDownloadMirror(w http.ResponseWriter, r *http.Request) {
	art := filepath.Base(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/dl/")))
	validPrefix := strings.HasPrefix(art, "telax-manager-") ||
		strings.HasPrefix(art, "telax-hub-") ||
		strings.HasPrefix(art, "telax-node-") ||
		strings.HasPrefix(art, "telax-client-")
	if art == "" || art == "." || art == "/" || !validPrefix {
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
		if _, _, err := g.requireCaller(w, r); err != nil {
			writeErr(w, err)
			return
		}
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
	if _, _, err := g.requireCaller(w, r); err != nil {
		writeErr(w, err)
		return
	}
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
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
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
		rec, err := g.svc.SubmitJobForCaller(r.Context(), caller, req)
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
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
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
		b, err := g.svc.SubmitShardedBatchForCaller(r.Context(), caller, req)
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
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		list, err := g.svc.ListReviewPipelines(r.Context(), r.URL.Query().Get("project_id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, list)
	case http.MethodPost:
		if !auth.UserCan(caller, auth.ActionGradeReview) {
			writeErr(w, errs.NewWithDetail(
				errs.CodeForbidden,
				"权限不足：当前账户无权创建 ABCD 审查流水线",
				map[string]any{"required_action": string(auth.ActionGradeReview), "user_roles": caller.EffectiveRoles()},
			))
			return
		}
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
	if _, _, err := g.requireCaller(w, r); err != nil {
		writeErr(w, err)
		return
	}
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
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	itemID := r.URL.Query().Get("item_id")
	var req protocol.GradeShotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	updated, err := g.svc.GradeReviewShotForCaller(r.Context(), caller, itemID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, updated)
}

func (g *Gateway) handlePipelineExport(w http.ResponseWriter, r *http.Request) {
	if _, _, err := g.requireCaller(w, r); err != nil {
		writeErr(w, err)
		return
	}
	rep, err := g.svc.ExportReviewAgentReport(r.Context(), r.URL.Query().Get("pipeline_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]any{"markdown": rep})
}

func (g *Gateway) handleChats(w http.ResponseWriter, r *http.Request) {
	if _, _, err := g.requireCaller(w, r); err != nil {
		writeErr(w, err)
		return
	}
	list, err := g.svc.ListChatConversations(r.Context(), r.URL.Query().Get("project_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, list)
}

func (g *Gateway) handleChatMessages(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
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
		conv, msgs, err := g.svc.SendChatMessageForCaller(r.Context(), caller, dto.ProjectID, dto.ConversationID, dto.Title, dto.Content)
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
	var detail map[string]any
	status := http.StatusInternalServerError

	if errors.As(err, &appErr) {
		code = appErr.Code
		msg = appErr.Message
		detail = appErr.Detail
		switch code {
		case errs.CodeInvalidArgument, errs.CodeRangeInvalid:
			status = http.StatusBadRequest
		case errs.CodeUnauthorized, errs.CodePairingExpired:
			status = http.StatusUnauthorized
		case errs.CodeForbidden, errs.CodeNodeCeilingBlocked, errs.CodeAccountDisabled, errs.CodePairingLocked:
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
		Detail:    detail,
		RequestID: w.Header().Get("X-Request-ID"),
	})
}
