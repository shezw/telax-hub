/*
   telax-manager
   internal/application/hub/usecase.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package hub orchestrates TelaX Manager IAM/ACL, 30-day sessions, pairing, WS fleet scheduling, and P2P blob tracking.
package hub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"

	"github.com/shezw/telax-manager/internal/domain/studio"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/pairing"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
	"github.com/shezw/telax-proto/qr"
)

// Repository defines the full persistence boundary consumed by Service.
type Repository interface {
	GetUserByID(ctx context.Context, userID string) (protocol.UserRecord, bool, error)
	GetUserByUsername(ctx context.Context, username string) (protocol.UserRecord, bool, error)
	SaveUser(ctx context.Context, u protocol.UserRecord) error
	DeleteUser(ctx context.Context, userID string) error
	ListUsers(ctx context.Context) ([]protocol.UserRecord, error)

	GetAuthPolicy(ctx context.Context) (protocol.AuthPolicy, error)
	SaveAuthPolicy(ctx context.Context, p protocol.AuthPolicy) error

	SaveSession(ctx context.Context, sess protocol.UserSessionRecord) error
	GetSession(ctx context.Context, sessionID string) (protocol.UserSessionRecord, bool, error)
	ListSessions(ctx context.Context) ([]protocol.UserSessionRecord, error)

	UpsertPublicResource(ctx context.Context, res protocol.PublicResourceRecord) error
	GetPublicResource(ctx context.Context, resourceID string) (protocol.PublicResourceRecord, bool, error)
	ListPublicResources(ctx context.Context) ([]protocol.PublicResourceRecord, error)
	DeletePublicResource(ctx context.Context, resourceID string) error

	SaveProject(ctx context.Context, p protocol.ProjectRecord) error
	ListProjectsForUser(ctx context.Context, userID string, viewAll bool) ([]protocol.ProjectRecord, error)

	SaveInvite(ctx context.Context, inv studio.InviteSession) error
	ListActiveInvites(ctx context.Context, now time.Time) ([]studio.InviteSession, error)
	UpdateInvite(ctx context.Context, inv studio.InviteSession) error

	UpsertNode(ctx context.Context, node studio.ComputeNode) error
	ListNodes(ctx context.Context) ([]studio.ComputeNode, error)
	GetNode(ctx context.Context, nodeID string) (studio.ComputeNode, bool, error)

	UpsertBlobLocation(ctx context.Context, req protocol.BlobAnnounceRequest, now time.Time) error
	GetTrackedBlob(ctx context.Context, sha256Hex string) (studio.TrackedBlob, bool, error)

	SaveAsset(ctx context.Context, a protocol.AssetRecord) error
	ListAssets(ctx context.Context, projectID string) ([]protocol.AssetRecord, error)
	ToggleAssetFavorite(ctx context.Context, assetID string, fav bool) error

	SaveJob(ctx context.Context, job protocol.JobRecord) error
	GetJob(ctx context.Context, jobID string) (protocol.JobRecord, bool, error)
	ListJobs(ctx context.Context) ([]protocol.JobRecord, error)

	SaveBatch(ctx context.Context, b protocol.BatchRunRecord) error
	ListBatches(ctx context.Context, projectID string) ([]protocol.BatchRunRecord, error)

	SavePipeline(ctx context.Context, p protocol.ReviewPipelineRecord, items []protocol.ReviewItemRecord) error
	ListPipelines(ctx context.Context, projectID string) ([]protocol.ReviewPipelineRecord, error)
	ListReviewItems(ctx context.Context, pipelineID string) ([]protocol.ReviewItemRecord, error)
	GetReviewItem(ctx context.Context, itemID string) (protocol.ReviewItemRecord, bool, error)
	UpdateReviewItemOptimistic(ctx context.Context, next protocol.ReviewItemRecord, expectedVersion int64) (protocol.ReviewItemRecord, error)

	SaveConversation(ctx context.Context, c protocol.ChatConversationRecord) error
	ListConversations(ctx context.Context, projectID string) ([]protocol.ChatConversationRecord, error)
	AppendChatMessage(ctx context.Context, m protocol.ChatMessageRecord) error
	ListChatMessages(ctx context.Context, conversationID string) ([]protocol.ChatMessageRecord, error)
}

// NodeDispatcher pushes assigned jobs or administrative control messages to live WebSocket worker sessions.
type NodeDispatcher interface {
	DispatchJob(nodeID string, job protocol.JobRecord) bool
	SendControl(nodeID string, ctrl protocol.NodeControlPayload) bool
	BroadcastEvent(eventType string, payload any)
}

// Config holds application-level pairing, token signing, and endpoint parameters for Service.
type Config struct {
	HubName           string
	DefaultEndpoints  []string
	PagesBaseURL      string
	CertThumbprint    string
	TokenSecret       []byte
	InviteTTL         time.Duration
	JobLeaseTTL       time.Duration
	MaxFailedAttempts int
}

// InviteBundle packages the 6-digit PIN, personalized GitHub Pages link, deep-link URI, and QR outputs.
type InviteBundle struct {
	SessionID  string                 `json:"session_id"`
	PIN        string                 `json:"pin"`
	PINDisplay string                 `json:"pin_display"`
	Role       platform.ComponentRole `json:"role"`
	Endpoints  []string               `json:"endpoints"`
	PagesURL   string                 `json:"pages_url"`
	PairURI    string                 `json:"pair_uri"`
	PixelSVGQR string                 `json:"pixel_svg_qr"`
	TerminalQR string                 `json:"-"`
	TTLSeconds int64                  `json:"ttl_seconds"`
	MaxUses    int                    `json:"max_uses"`
	ExpiresAt  time.Time              `json:"expires_at"`
}

// Service implements TelaX Manager core use cases with explicit dependency injection.
type Service struct {
	repo       Repository
	cfg        Config
	signer     *auth.Signer
	now        func() time.Time
	dispatchMu sync.RWMutex
	dispatcher NodeDispatcher
}

// NewService constructs a TelaX Manager application service.
func NewService(repo Repository, cfg Config) *Service {
	if cfg.InviteTTL <= 0 {
		cfg.InviteTTL = 24 * time.Hour
	}
	if cfg.JobLeaseTTL <= 0 {
		cfg.JobLeaseTTL = 3 * time.Minute
	}
	if cfg.MaxFailedAttempts <= 0 {
		cfg.MaxFailedAttempts = 5
	}
	if cfg.HubName == "" {
		cfg.HubName = "TelaX-Manager"
	}
	secret := cfg.TokenSecret
	if len(secret) == 0 {
		secret = []byte("telax-default-studio-hmac-key-" + cfg.HubName)
	}
	return &Service{
		repo:   repo,
		cfg:    cfg,
		signer: auth.NewSigner(secret),
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// SetNowFunc overrides the wall clock for deterministic session TTL and auto-renewal testing.
func (s *Service) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

// SetDispatcher attaches a live WebSocket multiplexer for immediate push dispatch and collaboration broadcasts.
func (s *Service) SetDispatcher(d NodeDispatcher) {
	s.dispatchMu.Lock()
	s.dispatcher = d
	s.dispatchMu.Unlock()
}

// Signer exposes the Manager's HMAC token signer for middleware and stream token verification.
func (s *Service) Signer() *auth.Signer {
	return s.signer
}

// HubMeta returns the configured Manager display name and advertised LAN endpoints.
func (s *Service) HubMeta() (string, []string) {
	return s.cfg.HubName, append([]string(nil), s.cfg.DefaultEndpoints...)
}

func (s *Service) emit(eventType string, payload any) {
	s.dispatchMu.RLock()
	d := s.dispatcher
	s.dispatchMu.RUnlock()
	if d != nil {
		d.BroadcastEvent(eventType, payload)
	}
}

// CreateInvite mints a 6-digit random PIN using the default service InviteTTL.
func (s *Service) CreateInvite(ctx context.Context, role platform.ComponentRole, endpoints []string, maxUses int) (InviteBundle, error) {
	return s.CreateInviteWithTTL(ctx, role, endpoints, maxUses, s.cfg.InviteTTL)
}

// CreateInviteWithTTL mints a 6-digit random PIN with an explicit validity duration, personalized link, and QR codes.
func (s *Service) CreateInviteWithTTL(ctx context.Context, role platform.ComponentRole, endpoints []string, maxUses int, ttl time.Duration) (InviteBundle, error) {
	if len(endpoints) == 0 {
		endpoints = s.cfg.DefaultEndpoints
	}
	if maxUses <= 0 {
		maxUses = 20
	}
	if ttl <= 0 {
		ttl = s.cfg.InviteTTL
	}
	if ttl < time.Minute {
		ttl = time.Minute
	}
	if ttl > 3650*24*time.Hour {
		ttl = 3650 * 24 * time.Hour
	}
	pin, err := pairing.GeneratePIN()
	if err != nil {
		return InviteBundle{}, err
	}
	params := pairing.InviteParams{
		HubEndpoints:   endpoints,
		PIN:            pin,
		Role:           role,
		CertThumbprint: s.cfg.CertThumbprint,
		HubName:        s.cfg.HubName,
	}
	pagesURL, err := pairing.BuildPagesURL(s.cfg.PagesBaseURL, params)
	if err != nil {
		return InviteBundle{}, err
	}
	pairURI, err := pairing.BuildPairURI(params)
	if err != nil {
		return InviteBundle{}, err
	}
	mat, err := qr.Encode(pagesURL)
	if err != nil {
		return InviteBundle{}, err
	}

	now := s.now()
	sess := studio.InviteSession{
		ID:             randomHexID("inv", 8),
		PIN:            pin,
		Role:           role,
		CertThumbprint: s.cfg.CertThumbprint,
		MaxUses:        maxUses,
		MaxFailures:    s.cfg.MaxFailedAttempts,
		ExpiresAt:      now.Add(ttl),
		CreatedAt:      now,
	}
	if err := s.repo.SaveInvite(ctx, sess); err != nil {
		return InviteBundle{}, err
	}

	return InviteBundle{
		SessionID:  sess.ID,
		PIN:        pin,
		PINDisplay: pin[:3] + "-" + pin[3:],
		Role:       role,
		Endpoints:  append([]string(nil), endpoints...),
		PagesURL:   pagesURL,
		PairURI:    pairURI,
		PixelSVGQR: mat.RenderPixelSVG(224),
		TerminalQR: mat.RenderTerminal(),
		TTLSeconds: int64(ttl / time.Second),
		MaxUses:    maxUses,
		ExpiresAt:  sess.ExpiresAt,
	}, nil
}

// ExchangeInvite validates a 6-digit PIN, enforces brute-force lockout, signs a token, and registers the device.
func (s *Service) ExchangeInvite(ctx context.Context, req protocol.PairExchangeRequest) (protocol.PairExchangeResponse, error) {
	pin, err := pairing.NormalizePIN(req.PIN)
	if err != nil {
		return protocol.PairExchangeResponse{}, err
	}
	role := platform.ComponentRole(req.Role)
	if !platform.IsSupported(role, req.OS, req.Arch) {
		return protocol.PairExchangeResponse{}, errs.New(
			errs.CodeInvalidArgument,
			"unsupported OS/Arch target for role "+req.Role+": "+req.OS+"-"+req.Arch,
		)
	}

	now := s.now()
	sessions, err := s.repo.ListActiveInvites(ctx, now)
	if err != nil {
		return protocol.PairExchangeResponse{}, err
	}
	if len(sessions) == 0 {
		return protocol.PairExchangeResponse{}, errs.New(errs.CodePairingExpired, "当前没有生效中的配对口令，请在 Manager 端刷新生成")
	}

	var matched *studio.InviteSession
	for i := range sessions {
		if sessions[i].Role == role && sessions[i].PIN == pin {
			matched = &sessions[i]
			break
		}
	}
	if matched == nil {
		locked := false
		for _, sess := range sessions {
			if sess.Role != role {
				continue
			}
			verr := sess.VerifyAndConsume(pin, now)
			_ = s.repo.UpdateInvite(ctx, sess)
			if aerr, ok := verr.(*errs.AppError); ok && aerr.Code == errs.CodePairingLocked {
				locked = true
			}
		}
		if locked {
			return protocol.PairExchangeResponse{}, errs.New(errs.CodePairingLocked, "配对口令错误次数超限，当前口令已锁定")
		}
		return protocol.PairExchangeResponse{}, errs.New(errs.CodeUnauthorized, "6位配对口令不正确")
	}

	if err := matched.VerifyAndConsume(pin, now); err != nil {
		_ = s.repo.UpdateInvite(ctx, *matched)
		return protocol.PairExchangeResponse{}, err
	}
	if err := s.repo.UpdateInvite(ctx, *matched); err != nil {
		return protocol.PairExchangeResponse{}, err
	}

	deviceID := randomHexID(string(role), 6)
	if role == platform.RoleNode && req.NodeSpec != nil {
		node := studio.ComputeNode{
			ID:             deviceID,
			Name:           firstNonEmpty(req.NodeSpec.Name, req.DeviceName, deviceID),
			OS:             req.OS,
			Arch:           req.Arch,
			P2PEndpoint:    req.NodeSpec.P2PEndpoint,
			InstallDir:     req.NodeSpec.InstallDir,
			DownloadDir:    req.NodeSpec.DownloadDir,
			SeedingEnabled: req.NodeSpec.SeedingEnabled,
			SeedingQuotaGB: req.NodeSpec.SeedingQuotaGB,
			Capabilities:   req.NodeSpec.Capabilities,
			InstalledPacks: req.NodeSpec.InstalledPacks,
			GPUs:           req.NodeSpec.GPUs,
			Metrics:        req.NodeSpec.Metrics,
			ResourceDirs:   req.NodeSpec.ResourceDirs,
			Online:         true,
			LastSeenAt:     now,
		}
		if err := s.repo.UpsertNode(ctx, node); err != nil {
			return protocol.PairExchangeResponse{}, err
		}
		s.syncNodePublicResources(ctx, node)
		s.emit(protocol.WSHubFleetUpdate, node)
	}

	tok, err := s.signer.SignSession(auth.SessionClaims{
		Subject:   deviceID,
		DeviceID:  deviceID,
		Role:      protocol.StudioRoleNodeOps,
		Roles:     []protocol.StudioRole{protocol.StudioRoleNodeOps},
		ExpiresAt: now.Add(365 * 24 * time.Hour).Unix(),
	})
	if err != nil {
		return protocol.PairExchangeResponse{}, err
	}

	return protocol.PairExchangeResponse{
		DeviceID:    deviceID,
		HubName:     s.cfg.HubName,
		ManagerName: s.cfg.HubName,
		AccessToken: tok,
		IssuedAt:    now,
	}, nil
}

// HeartbeatNode refreshes a worker node's online status, compute metrics, resource directory ceilings, and queued job drain.
func (s *Service) HeartbeatNode(ctx context.Context, reg protocol.NodeRegistration) (studio.ComputeNode, error) {
	if reg.NodeID == "" {
		return studio.ComputeNode{}, errs.New(errs.CodeInvalidArgument, "node_id is required")
	}
	if !platform.IsSupported(platform.RoleNode, reg.OS, reg.Arch) {
		return studio.ComputeNode{}, errs.New(errs.CodeInvalidArgument, "unsupported node target: "+reg.OS+"-"+reg.Arch)
	}
	existing, exists, _ := s.repo.GetNode(ctx, reg.NodeID)
	activeJobs := 0
	if exists {
		activeJobs = existing.ActiveJobs
	}
	dirs := reg.ResourceDirs
	if len(dirs) == 0 && exists {
		dirs = existing.ResourceDirs
	}
	metrics := reg.Metrics
	if len(metrics.ComputeTypes) == 0 && metrics.FP16TFLOPS <= 0 && exists {
		metrics = existing.Metrics
	}
	node := studio.ComputeNode{
		ID:             reg.NodeID,
		Name:           firstNonEmpty(reg.Name, existing.Name, reg.NodeID),
		OS:             reg.OS,
		Arch:           reg.Arch,
		P2PEndpoint:    firstNonEmpty(reg.P2PEndpoint, existing.P2PEndpoint),
		InstallDir:     firstNonEmpty(reg.InstallDir, existing.InstallDir),
		DownloadDir:    firstNonEmpty(reg.DownloadDir, existing.DownloadDir),
		SeedingEnabled: reg.SeedingEnabled,
		SeedingQuotaGB: reg.SeedingQuotaGB,
		Capabilities:   reg.Capabilities,
		InstalledPacks: reg.InstalledPacks,
		GPUs:           reg.GPUs,
		Metrics:        metrics,
		ResourceDirs:   dirs,
		ActiveJobs:     activeJobs,
		Online:         true,
		LastSeenAt:     s.now(),
	}
	if err := s.repo.UpsertNode(ctx, node); err != nil {
		return studio.ComputeNode{}, err
	}
	s.syncNodePublicResources(ctx, node)
	s.emit(protocol.WSHubFleetUpdate, node)
	s.DrainQueuedJobs(ctx)
	return node, nil
}

// syncNodePublicResources synchronizes a node's ResourceDirs into the Manager public resource catalog while preserving manual per-user ACLs.
func (s *Service) syncNodePublicResources(ctx context.Context, node studio.ComputeNode) {
	pol, _ := s.repo.GetAuthPolicy(ctx)
	defPerm := protocol.NormalizeResourcePerm(pol.DefaultResourcePerm, protocol.PermReadDownload)
	now := s.now()

	activeIDs := make(map[string]bool, len(node.ResourceDirs))
	for _, d := range node.ResourceDirs {
		if d.ID == "" || !d.Enabled {
			continue
		}
		resID := "res_" + node.ID + "_" + d.ID
		activeIDs[resID] = true
		nodeMax := protocol.NormalizeResourcePerm(d.MaxPermission, protocol.PermReadDownload)

		cur, exists, _ := s.repo.GetPublicResource(ctx, resID)
		if !exists {
			cur = protocol.PublicResourceRecord{
				ID:              resID,
				NodeID:          node.ID,
				DirID:           d.ID,
				Name:            firstNonEmpty(d.Name, d.ID),
				Category:        firstNonEmpty(d.Category, "models"),
				DefaultUserPerm: defPerm,
				UserPermissions: make(map[string]protocol.ResourcePerm),
			}
		}
		cur.NodeName = node.Name
		cur.NodeOnline = node.Online
		cur.P2PEndpoint = node.P2PEndpoint
		if cur.Name == "" {
			cur.Name = firstNonEmpty(d.Name, d.ID)
		}
		if d.Category != "" {
			cur.Category = d.Category
		}
		cur.NodePath = d.Path
		cur.NodeMaxPerm = nodeMax
		cur.FileCount = d.FileCount
		cur.TotalBytes = d.TotalBytes
		cur.Files = d.Files
		cur.UpdatedAt = now
		_ = s.repo.UpsertPublicResource(ctx, cur)
	}

	// Remove disabled/deleted node dirs from catalog for this node
	allRes, _ := s.repo.ListPublicResources(ctx)
	for _, r := range allRes {
		if r.NodeID == node.ID && !activeIDs[r.ID] {
			_ = s.repo.DeletePublicResource(ctx, r.ID)
		}
	}
}

// MarkNodeOffline marks a disconnected WebSocket node offline and immediately re-routes any leased jobs.
func (s *Service) MarkNodeOffline(ctx context.Context, nodeID string) {
	node, ok, err := s.repo.GetNode(ctx, nodeID)
	if err != nil || !ok {
		return
	}
	node.Online = false
	node.ActiveJobs = 0
	_ = s.repo.UpsertNode(ctx, node)

	allRes, _ := s.repo.ListPublicResources(ctx)
	for _, r := range allRes {
		if r.NodeID == nodeID {
			r.NodeOnline = false
			_ = s.repo.UpsertPublicResource(ctx, r)
		}
	}
	s.emit(protocol.WSHubFleetUpdate, node)

	jobs, _ := s.repo.ListJobs(ctx)
	for _, j := range jobs {
		if j.AssignedNodeID == nodeID && j.Status == "running" {
			j.AssignedNodeID = ""
			j.Status = "queued"
			j.LeaseUntil = nil
			j.UpdatedAt = s.now()
			_ = s.repo.SaveJob(ctx, j)
			s.emit(protocol.WSHubJobUpdate, j)
		}
	}
	s.DrainQueuedJobs(ctx)
}

// ListNodes returns the registered studio compute fleet.
func (s *Service) ListNodes(ctx context.Context) ([]studio.ComputeNode, error) {
	return s.repo.ListNodes(ctx)
}

// ControlNode sends an administrative instruction (free_vram, install_pack, toggle_seeding) to a worker node.
func (s *Service) ControlNode(ctx context.Context, ctrl protocol.NodeControlPayload) error {
	node, ok, err := s.repo.GetNode(ctx, ctrl.NodeID)
	if err != nil || !ok {
		return errs.New(errs.CodeNotFound, "target node not found")
	}
	if ctrl.Action == "toggle_seeding" && ctrl.SeedingEnabled != nil {
		node.SeedingEnabled = *ctrl.SeedingEnabled
		_ = s.repo.UpsertNode(ctx, node)
		s.emit(protocol.WSHubFleetUpdate, node)
	}
	if ctrl.Action == "install_pack" && ctrl.PackID != "" {
		for _, pk := range protocol.StandardCapabilityPacks() {
			if pk.ID == ctrl.PackID {
				node.InstalledPacks = appendUnique(node.InstalledPacks, pk.ID)
				for _, c := range pk.ProvidesCaps {
					node.Capabilities = appendUnique(node.Capabilities, c)
				}
				_ = s.repo.UpsertNode(ctx, node)
				s.emit(protocol.WSHubFleetUpdate, node)
			}
		}
	}
	s.dispatchMu.RLock()
	d := s.dispatcher
	s.dispatchMu.RUnlock()
	if d != nil {
		d.SendControl(ctrl.NodeID, ctrl)
	}
	return nil
}

// CheckBlobs checks which SHA-256 digests already exist in the P2P swarm for 0-byte deduplication.
func (s *Service) CheckBlobs(ctx context.Context, digests []string) (protocol.BlobCheckResponse, error) {
	var res protocol.BlobCheckResponse
	for _, dg := range digests {
		if _, ok, err := s.repo.GetTrackedBlob(ctx, dg); err == nil && ok {
			res.Existing = append(res.Existing, dg)
		} else {
			res.Missing = append(res.Missing, dg)
		}
	}
	return res, nil
}

// AnnounceBlob registers a shared model or media asset seeded by a node in Manager's 0-byte P2P tracker.
func (s *Service) AnnounceBlob(ctx context.Context, req protocol.BlobAnnounceRequest) error {
	if req.NodeID == "" || req.Manifest.BlobSHA256 == "" {
		return errs.New(errs.CodeInvalidArgument, "node_id and manifest.blob_sha256 are required")
	}
	node, ok, err := s.repo.GetNode(ctx, req.NodeID)
	if err != nil {
		return err
	}
	if !ok {
		return errs.New(errs.CodeNotFound, "seeder node is not registered")
	}
	if req.P2PEndpoint == "" {
		req.P2PEndpoint = node.P2PEndpoint
	}
	return s.repo.UpsertBlobLocation(ctx, req, s.now())
}

// LocateBlob returns the chunk manifest and ranked online peer seeders with signed stream tokens.
func (s *Service) LocateBlob(ctx context.Context, sha256Hex string) (protocol.BlobLocateResponse, error) {
	tb, ok, err := s.repo.GetTrackedBlob(ctx, sha256Hex)
	if err != nil {
		return protocol.BlobLocateResponse{}, err
	}
	if !ok {
		return protocol.BlobLocateResponse{}, errs.New(errs.CodeNotFound, "blob sha256 not registered in studio tracker")
	}

	now := s.now()
	var peers []protocol.PeerSource
	for nodeID, loc := range tb.Locations {
		node, exists, err := s.repo.GetNode(ctx, nodeID)
		if err != nil || !exists || !node.Online || !node.SeedingEnabled {
			continue
		}
		ep := firstNonEmpty(loc.P2PEndpoint, node.P2PEndpoint)
		if ep == "" {
			continue
		}
		score := 100 - node.ActiveJobs*15
		if score < 10 {
			score = 10
		}
		readTok, _ := s.signer.SignStream(sha256Hex, node.ID, now.Add(30*time.Minute))
		peers = append(peers, protocol.PeerSource{
			NodeID:      node.ID,
			NodeName:    node.Name,
			P2PEndpoint: ep,
			ReadToken:   readTok,
			SpeedScore:  score,
		})
	}
	sort.Slice(peers, func(i, j int) bool {
		return peers[i].SpeedScore > peers[j].SpeedScore
	})

	return protocol.BlobLocateResponse{
		LogicalName: tb.LogicalName,
		Kind:        tb.Kind,
		Manifest:    tb.Manifest,
		Peers:       peers,
	}, nil
}

// SubmitJob routes a generation task to the best capable GPU node.
func (s *Service) SubmitJob(ctx context.Context, req protocol.JobSubmitRequest) (protocol.JobRecord, error) {
	return s.submitJobWithSubmitter(ctx, "", req)
}

func (s *Service) submitJobWithSubmitter(ctx context.Context, submitterID string, req protocol.JobSubmitRequest) (protocol.JobRecord, error) {
	now := s.now()
	rec := protocol.JobRecord{
		JobID:          randomHexID("job", 8),
		ProjectID:      firstNonEmpty(req.ProjectID, "proj_default"),
		BatchID:        req.BatchID,
		SubmitterID:    submitterID,
		Scene:          firstNonEmpty(req.Scene, "video_swap"),
		RequiredCaps:   req.RequiredCaps,
		MinVRAMMB:      req.MinVRAMMB,
		PinnedNodeID:   req.PinnedNodeID,
		Priority:       req.Priority,
		Status:         "queued",
		ParametersJSON: req.ParametersJSON,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	chosen, err := s.pickBestNode(ctx, rec)
	if err != nil {
		return protocol.JobRecord{}, err
	}
	leaseExp := now.Add(s.cfg.JobLeaseTTL)
	rec.AssignedNodeID = chosen.ID
	rec.Status = "running"
	rec.LeaseUntil = &leaseExp

	chosen.ActiveJobs++
	_ = s.repo.UpsertNode(ctx, chosen)
	if err := s.repo.SaveJob(ctx, rec); err != nil {
		return protocol.JobRecord{}, err
	}

	s.dispatchMu.RLock()
	d := s.dispatcher
	s.dispatchMu.RUnlock()
	if d != nil {
		d.DispatchJob(chosen.ID, rec)
		d.BroadcastEvent(protocol.WSHubJobUpdate, rec)
	}
	return rec, nil
}

func (s *Service) pickBestNode(ctx context.Context, rec protocol.JobRecord) (studio.ComputeNode, error) {
	nodes, err := s.repo.ListNodes(ctx)
	if err != nil {
		return studio.ComputeNode{}, err
	}
	var candidates []studio.ComputeNode
	for _, n := range nodes {
		if rec.PinnedNodeID != "" && n.ID != rec.PinnedNodeID {
			continue
		}
		if n.Supports(rec.RequiredCaps, rec.MinVRAMMB) {
			candidates = append(candidates, n)
		}
	}
	if len(candidates) == 0 {
		return studio.ComputeNode{}, errs.New(errs.CodeNoCapableNode, "当前无满足所需算力类型与显存指标的在线节点")
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].ActiveJobs != candidates[j].ActiveJobs {
			return candidates[i].ActiveJobs < candidates[j].ActiveJobs
		}
		if candidates[i].Metrics.ComputeScore != candidates[j].Metrics.ComputeScore {
			return candidates[i].Metrics.ComputeScore > candidates[j].Metrics.ComputeScore
		}
		return candidates[i].MaxFreeVRAMMB() > candidates[j].MaxFreeVRAMMB()
	})
	return candidates[0], nil
}

// DrainQueuedJobs assigns any queued or lease-expired jobs onto online capable nodes.
func (s *Service) DrainQueuedJobs(ctx context.Context) {
	jobs, err := s.repo.ListJobs(ctx)
	if err != nil {
		return
	}
	now := s.now()
	for _, j := range jobs {
		expired := j.Status == "running" && j.LeaseUntil != nil && now.After(*j.LeaseUntil)
		if j.Status != "queued" && !expired {
			continue
		}
		chosen, err := s.pickBestNode(ctx, j)
		if err != nil {
			continue
		}
		leaseExp := now.Add(s.cfg.JobLeaseTTL)
		j.AssignedNodeID = chosen.ID
		j.Status = "running"
		j.LeaseUntil = &leaseExp
		j.UpdatedAt = now
		chosen.ActiveJobs++
		_ = s.repo.UpsertNode(ctx, chosen)
		_ = s.repo.SaveJob(ctx, j)

		s.dispatchMu.RLock()
		d := s.dispatcher
		s.dispatchMu.RUnlock()
		if d != nil {
			d.DispatchJob(chosen.ID, j)
			d.BroadcastEvent(protocol.WSHubJobUpdate, j)
		}
	}
}

// ReportJobProgress updates job percentage, compiled CLI string, and extends the worker lease.
func (s *Service) ReportJobProgress(ctx context.Context, p protocol.JobProgressPayload) error {
	job, ok, err := s.repo.GetJob(ctx, p.JobID)
	if err != nil || !ok {
		return errs.New(errs.CodeNotFound, "job not found")
	}
	now := s.now()
	leaseExp := now.Add(s.cfg.JobLeaseTTL)
	job.ProgressPct = p.ProgressPct
	if p.Command != "" {
		job.Command = p.Command
	}
	job.LeaseUntil = &leaseExp
	job.UpdatedAt = now
	if err := s.repo.SaveJob(ctx, job); err != nil {
		return err
	}
	s.emit(protocol.WSHubJobUpdate, job)
	return nil
}

// CompleteJob registers output + L2 WebP derivatives in the P2P tracker, indexes the L1 asset, and updates batch progress.
func (s *Service) CompleteJob(ctx context.Context, done protocol.JobCompletePayload) (protocol.AssetRecord, error) {
	job, ok, err := s.repo.GetJob(ctx, done.JobID)
	if err != nil || !ok {
		return protocol.AssetRecord{}, errs.New(errs.CodeNotFound, "job not found")
	}
	if err := s.AnnounceBlob(ctx, done.RawBlob); err != nil {
		return protocol.AssetRecord{}, err
	}
	var thumbSHA, scrubSHA string
	if done.ThumbBlob != nil && done.ThumbBlob.Manifest.BlobSHA256 != "" {
		_ = s.AnnounceBlob(ctx, *done.ThumbBlob)
		thumbSHA = done.ThumbBlob.Manifest.BlobSHA256
	}
	if done.ScrubBlob != nil && done.ScrubBlob.Manifest.BlobSHA256 != "" {
		_ = s.AnnounceBlob(ctx, *done.ScrubBlob)
		scrubSHA = done.ScrubBlob.Manifest.BlobSHA256
	}

	now := s.now()
	asset := protocol.AssetRecord{
		ID:             randomHexID("ast", 8),
		ProjectID:      job.ProjectID,
		Name:           firstNonEmpty(done.LogicalName, done.RawBlob.LogicalName),
		CreatorID:      job.SubmitterID,
		ExecutedNodeID: done.NodeID,
		Scene:          job.Scene,
		BlobSHA256:     done.RawBlob.Manifest.BlobSHA256,
		ThumbSHA256:    thumbSHA,
		ScrubSHA256:    scrubSHA,
		Meta:           done.Meta,
		Params:         done.ResolvedParams,
		Command:        firstNonEmpty(done.Command, job.Command),
		CreatedAt:      now,
	}
	s.hydrateAssetURLs(&asset)
	if err := s.repo.SaveAsset(ctx, asset); err != nil {
		return protocol.AssetRecord{}, err
	}

	job.Status = "succeeded"
	job.ProgressPct = 100
	job.OutputAssetID = asset.ID
	job.Command = asset.Command
	job.LeaseUntil = nil
	job.UpdatedAt = now
	_ = s.repo.SaveJob(ctx, job)

	if node, exists, _ := s.repo.GetNode(ctx, done.NodeID); exists {
		if node.ActiveJobs > 0 {
			node.ActiveJobs--
		}
		_ = s.repo.UpsertNode(ctx, node)
	}
	if job.BatchID != "" {
		s.advanceBatchCounter(ctx, job.ProjectID, job.BatchID, true)
	}

	s.emit(protocol.WSHubJobUpdate, job)
	s.emit(protocol.WSHubAssetAdded, asset)
	return asset, nil
}

// FailJob records a terminal worker failure and updates batch counters.
func (s *Service) FailJob(ctx context.Context, fail protocol.JobFailedPayload) error {
	job, ok, err := s.repo.GetJob(ctx, fail.JobID)
	if err != nil || !ok {
		return errs.New(errs.CodeNotFound, "job not found")
	}
	job.Status = "failed"
	job.ErrorMsg = fail.ErrorMsg
	job.LeaseUntil = nil
	job.UpdatedAt = s.now()
	_ = s.repo.SaveJob(ctx, job)

	if node, exists, _ := s.repo.GetNode(ctx, fail.NodeID); exists && node.ActiveJobs > 0 {
		node.ActiveJobs--
		_ = s.repo.UpsertNode(ctx, node)
	}
	if job.BatchID != "" {
		s.advanceBatchCounter(ctx, job.ProjectID, job.BatchID, false)
	}
	s.emit(protocol.WSHubJobUpdate, job)
	return nil
}

// ListJobs returns submitted jobs in reverse chronological order.
func (s *Service) ListJobs(ctx context.Context) ([]protocol.JobRecord, error) {
	return s.repo.ListJobs(ctx)
}

func randomHexID(prefix string, byteLen int) string {
	b := make([]byte, byteLen)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func appendUnique(slice []string, item string) []string {
	for _, x := range slice {
		if x == item {
			return slice
		}
	}
	return append(slice, item)
}
