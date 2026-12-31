/*
   telax-hub
   internal/application/hub/usecase.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package hub orchestrates TelaX Studio pairing, fleet scheduling, and zero-storage P2P blob tracking.
package hub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"time"

	"github.com/shezw/telax-hub/internal/domain/studio"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/pairing"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
	"github.com/shezw/telax-proto/qr"
)

// Repository defines the persistence boundary consumed by Service.
type Repository interface {
	SaveInvite(ctx context.Context, inv studio.InviteSession) error
	ListActiveInvites(ctx context.Context, now time.Time) ([]studio.InviteSession, error)
	UpdateInvite(ctx context.Context, inv studio.InviteSession) error
	UpsertNode(ctx context.Context, node studio.ComputeNode) error
	ListNodes(ctx context.Context) ([]studio.ComputeNode, error)
	GetNode(ctx context.Context, nodeID string) (studio.ComputeNode, bool, error)
	UpsertBlobLocation(ctx context.Context, req protocol.BlobAnnounceRequest, now time.Time) error
	GetTrackedBlob(ctx context.Context, sha256Hex string) (studio.TrackedBlob, bool, error)
	SaveJob(ctx context.Context, job protocol.JobRecord) error
	ListJobs(ctx context.Context) ([]protocol.JobRecord, error)
}

// Config holds application-level pairing and endpoint parameters for Service.
type Config struct {
	HubName           string
	DefaultEndpoints  []string
	PagesBaseURL      string
	CertThumbprint    string
	InviteTTL         time.Duration
	MaxFailedAttempts int
}

// InviteBundle packages the 6-digit PIN, personalized GitHub Pages link, deep-link URI, and QR outputs.
type InviteBundle struct {
	SessionID  string                 `json:"session_id"`
	PIN        string                 `json:"pin"`
	PINDisplay string                 `json:"pin_display"`
	Role       platform.ComponentRole `json:"role"`
	PagesURL   string                 `json:"pages_url"`
	PairURI    string                 `json:"pair_uri"`
	PixelSVGQR string                 `json:"pixel_svg_qr"`
	TerminalQR string                 `json:"-"`
	ExpiresAt  time.Time              `json:"expires_at"`
}

// Service implements TelaX Hub core use cases with explicit dependency injection.
type Service struct {
	repo Repository
	cfg  Config
	now  func() time.Time
}

// NewService constructs a Hub application service.
func NewService(repo Repository, cfg Config) *Service {
	if cfg.InviteTTL <= 0 {
		cfg.InviteTTL = 10 * time.Minute
	}
	if cfg.MaxFailedAttempts <= 0 {
		cfg.MaxFailedAttempts = 5
	}
	if cfg.HubName == "" {
		cfg.HubName = "TelaX-Studio-Hub"
	}
	return &Service{
		repo: repo,
		cfg:  cfg,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

// CreateInvite mints a 6-digit random PIN, personalized GitHub Pages URL, and both terminal & SVG QR codes.
func (s *Service) CreateInvite(ctx context.Context, role platform.ComponentRole, endpoints []string, maxUses int) (InviteBundle, error) {
	if len(endpoints) == 0 {
		endpoints = s.cfg.DefaultEndpoints
	}
	if maxUses <= 0 {
		maxUses = 1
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
		ExpiresAt:      now.Add(s.cfg.InviteTTL),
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
		PagesURL:   pagesURL,
		PairURI:    pairURI,
		PixelSVGQR: mat.RenderPixelSVG(224),
		TerminalQR: mat.RenderTerminal(),
		ExpiresAt:  sess.ExpiresAt,
	}, nil
}

// ExchangeInvite validates a 6-digit PIN against active sessions, enforces brute-force lockout, and registers the device.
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
		return protocol.PairExchangeResponse{}, errs.New(errs.CodePairingExpired, "no active pairing invite session")
	}

	var matched *studio.InviteSession
	for i := range sessions {
		if sessions[i].Role == role && sessions[i].PIN == pin {
			matched = &sessions[i]
			break
		}
	}
	if matched == nil {
		// Increment failure counter on active sessions of matching role to prevent 6-digit brute-force scanning.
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
			return protocol.PairExchangeResponse{}, errs.New(errs.CodePairingLocked, "pairing session locked after maximum failed attempts")
		}
		return protocol.PairExchangeResponse{}, errs.New(errs.CodeUnauthorized, "invalid 6-digit pairing code")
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
			SeedingEnabled: req.NodeSpec.SeedingEnabled,
			SeedingQuotaGB: req.NodeSpec.SeedingQuotaGB,
			Capabilities:   req.NodeSpec.Capabilities,
			GPUs:           req.NodeSpec.GPUs,
			Online:         true,
			LastSeenAt:     now,
		}
		if err := s.repo.UpsertNode(ctx, node); err != nil {
			return protocol.PairExchangeResponse{}, err
		}
	}

	return protocol.PairExchangeResponse{
		DeviceID:    deviceID,
		HubName:     s.cfg.HubName,
		AccessToken: randomHexID("tlx_tok", 24),
		IssuedAt:    now,
	}, nil
}

// HeartbeatNode refreshes a worker node's online status, GPU telemetry, and seeding settings.
func (s *Service) HeartbeatNode(ctx context.Context, reg protocol.NodeRegistration) (studio.ComputeNode, error) {
	if reg.NodeID == "" {
		return studio.ComputeNode{}, errs.New(errs.CodeInvalidArgument, "node_id is required")
	}
	if !platform.IsSupported(platform.RoleNode, reg.OS, reg.Arch) {
		return studio.ComputeNode{}, errs.New(errs.CodeInvalidArgument, "unsupported node target: "+reg.OS+"-"+reg.Arch)
	}
	node := studio.ComputeNode{
		ID:             reg.NodeID,
		Name:           firstNonEmpty(reg.Name, reg.NodeID),
		OS:             reg.OS,
		Arch:           reg.Arch,
		P2PEndpoint:    reg.P2PEndpoint,
		SeedingEnabled: reg.SeedingEnabled,
		SeedingQuotaGB: reg.SeedingQuotaGB,
		Capabilities:   reg.Capabilities,
		GPUs:           reg.GPUs,
		Online:         true,
		LastSeenAt:     s.now(),
	}
	if err := s.repo.UpsertNode(ctx, node); err != nil {
		return studio.ComputeNode{}, err
	}
	return node, nil
}

// ListNodes returns the registered studio compute fleet.
func (s *Service) ListNodes(ctx context.Context) ([]studio.ComputeNode, error) {
	return s.repo.ListNodes(ctx)
}

// AnnounceBlob registers a shared model or media asset seeded by a node in Hub's 0-byte P2P tracker.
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

// LocateBlob returns the chunk manifest and ranked online peer seeders for a SHA-256 digest.
func (s *Service) LocateBlob(ctx context.Context, sha256Hex string) (protocol.BlobLocateResponse, error) {
	tb, ok, err := s.repo.GetTrackedBlob(ctx, sha256Hex)
	if err != nil {
		return protocol.BlobLocateResponse{}, err
	}
	if !ok {
		return protocol.BlobLocateResponse{}, errs.New(errs.CodeNotFound, "blob sha256 not registered in studio tracker")
	}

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
		peers = append(peers, protocol.PeerSource{
			NodeID:      node.ID,
			NodeName:    node.Name,
			P2PEndpoint: ep,
			ReadToken:   randomHexID("p2p", 12),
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

// SubmitJob routes a generation task to either a pinned node or the best capable GPU node in the fleet.
func (s *Service) SubmitJob(ctx context.Context, req protocol.JobSubmitRequest) (protocol.JobRecord, error) {
	nodes, err := s.repo.ListNodes(ctx)
	if err != nil {
		return protocol.JobRecord{}, err
	}

	var candidates []studio.ComputeNode
	for _, n := range nodes {
		if req.PinnedNodeID != "" && n.ID != req.PinnedNodeID {
			continue
		}
		if n.Supports(req.RequiredCaps, req.MinVRAMMB) {
			candidates = append(candidates, n)
		}
	}
	if len(candidates) == 0 {
		return protocol.JobRecord{}, errs.New(errs.CodeNoCapableNode, "no online GPU node matches required capabilities and VRAM")
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].ActiveJobs != candidates[j].ActiveJobs {
			return candidates[i].ActiveJobs < candidates[j].ActiveJobs
		}
		return candidates[i].MaxFreeVRAMMB() > candidates[j].MaxFreeVRAMMB()
	})
	chosen := candidates[0]
	chosen.ActiveJobs++
	_ = s.repo.UpsertNode(ctx, chosen)

	rec := protocol.JobRecord{
		JobID:          randomHexID("job", 8),
		ProjectID:      firstNonEmpty(req.ProjectID, "default"),
		Scene:          req.Scene,
		RequiredCaps:   req.RequiredCaps,
		MinVRAMMB:      req.MinVRAMMB,
		PinnedNodeID:   req.PinnedNodeID,
		AssignedNodeID: chosen.ID,
		Priority:       req.Priority,
		Status:         "running",
		ParametersJSON: req.ParametersJSON,
		CreatedAt:      s.now(),
	}
	if err := s.repo.SaveJob(ctx, rec); err != nil {
		return protocol.JobRecord{}, err
	}
	return rec, nil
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
