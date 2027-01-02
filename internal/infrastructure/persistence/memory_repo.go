/*
   telax-manager
   internal/infrastructure/persistence/memory_repo.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

package persistence

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shezw/telax-manager/internal/domain/studio"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/protocol"
)

// persistedUser preserves PasscodeHash on disk even though protocol.UserRecord omits it on wire JSON.
type persistedUser struct {
	protocol.UserRecord
	PasscodeHash string `json:"passcode_hash,omitempty"`
}

type snapshotState struct {
	Users         map[string]persistedUser                 `json:"users"`
	Policy        protocol.AuthPolicy                      `json:"policy"`
	Sessions      map[string]protocol.UserSessionRecord    `json:"sessions"`
	Projects      map[string]protocol.ProjectRecord        `json:"projects"`
	Members       []protocol.ProjectMember                 `json:"members"`
	Invites       map[string]studio.InviteSession          `json:"invites"`
	Nodes         map[string]studio.ComputeNode            `json:"nodes"`
	Resources     map[string]protocol.PublicResourceRecord `json:"resources"`
	Blobs         map[string]studio.TrackedBlob            `json:"blobs"`
	Assets        []protocol.AssetRecord                   `json:"assets"`
	Jobs          []protocol.JobRecord                     `json:"jobs"`
	Batches       []protocol.BatchRunRecord                `json:"batches"`
	Pipelines     []protocol.ReviewPipelineRecord          `json:"pipelines"`
	ReviewItems   map[string]protocol.ReviewItemRecord     `json:"review_items"`
	Conversations []protocol.ChatConversationRecord        `json:"conversations"`
	Messages      map[string][]protocol.ChatMessageRecord  `json:"messages"`
}

// MemoryRepository provides a thread-safe repository with optional atomic file snapshot persistence.
type MemoryRepository struct {
	mu       sync.RWMutex
	filePath string
	st       snapshotState
}

// NewMemoryRepository allocates a seeded thread-safe repository.
func NewMemoryRepository() *MemoryRepository {
	return NewFileRepository("")
}

// NewFileRepository allocates a repository backed by an optional atomic JSON snapshot file on disk.
func NewFileRepository(snapshotPath string) *MemoryRepository {
	r := &MemoryRepository{
		filePath: snapshotPath,
		st: snapshotState{
			Users:       make(map[string]persistedUser),
			Sessions:    make(map[string]protocol.UserSessionRecord),
			Projects:    make(map[string]protocol.ProjectRecord),
			Invites:     make(map[string]studio.InviteSession),
			Nodes:       make(map[string]studio.ComputeNode),
			Resources:   make(map[string]protocol.PublicResourceRecord),
			Blobs:       make(map[string]studio.TrackedBlob),
			ReviewItems: make(map[string]protocol.ReviewItemRecord),
			Messages:    make(map[string][]protocol.ChatMessageRecord),
		},
	}
	if snapshotPath != "" {
		if raw, err := os.ReadFile(snapshotPath); err == nil && len(raw) > 0 {
			_ = json.Unmarshal(raw, &r.st)
		}
	}
	if r.st.Users == nil {
		r.st.Users = make(map[string]persistedUser)
	}
	if r.st.Sessions == nil {
		r.st.Sessions = make(map[string]protocol.UserSessionRecord)
	}
	if r.st.Resources == nil {
		r.st.Resources = make(map[string]protocol.PublicResourceRecord)
	}
	r.seedDefaults()
	return r
}

// DefaultStudioAuthPolicy returns the initial registration and 30-day session auto-renewal policy.
func DefaultStudioAuthPolicy() protocol.AuthPolicy {
	return protocol.AuthPolicy{
		AllowSelfRegister:    true,
		RequireInviteForReg:  false,
		DefaultRegisterRoles: []protocol.StudioRole{protocol.StudioRoleArtist},
		DefaultResourcePerm:  protocol.PermReadDownload,
		SessionTTLDays:       30,
		AutoRenewEnabled:     true,
	}
}

func (r *MemoryRepository) seedDefaults() {
	now := time.Now().UTC()
	if r.st.Policy.SessionTTLDays <= 0 {
		r.st.Policy = DefaultStudioAuthPolicy()
	}
	defaultHash, _ := auth.HashPassword("telax123")

	if len(r.st.Users) == 0 {
		defaults := []protocol.UserRecord{
			{
				ID:          "usr_admin",
				Username:    "admin",
				DisplayName: "Studio 总管理员",
				Roles:       []protocol.StudioRole{protocol.StudioRoleAdmin},
				GlobalRole:  protocol.StudioRoleAdmin,
				CreatedAt:   now,
			},
			{
				ID:          "usr_director",
				Username:    "director",
				DisplayName: "执行导演 (兼算力调度)",
				Roles:       []protocol.StudioRole{protocol.StudioRoleDirector, protocol.StudioRoleNodeOps},
				GlobalRole:  protocol.StudioRoleDirector,
				CreatedAt:   now,
			},
			{
				ID:          "usr_artist",
				Username:    "artist",
				DisplayName: "AIGC 视效制作师",
				Roles:       []protocol.StudioRole{protocol.StudioRoleArtist},
				GlobalRole:  protocol.StudioRoleArtist,
				CreatedAt:   now,
			},
			{
				ID:          "usr_reviewer",
				Username:    "reviewer",
				DisplayName: "审片质检员",
				Roles:       []protocol.StudioRole{protocol.StudioRoleReviewer},
				GlobalRole:  protocol.StudioRoleReviewer,
				CreatedAt:   now,
			},
			{
				ID:          "usr_viewer",
				Username:    "viewer",
				DisplayName: "外部审阅访客",
				Roles:       []protocol.StudioRole{protocol.StudioRoleViewer},
				GlobalRole:  protocol.StudioRoleViewer,
				CreatedAt:   now,
			},
		}
		for _, u := range defaults {
			u.PasscodeHash = defaultHash
			r.st.Users[u.ID] = persistedUser{UserRecord: u, PasscodeHash: defaultHash}
		}
	} else {
		for k, pu := range r.st.Users {
			pu.UserRecord.Roles = pu.UserRecord.EffectiveRoles()
			pu.UserRecord.GlobalRole = pu.UserRecord.Roles[0]
			if pu.PasscodeHash == "" {
				pu.PasscodeHash = defaultHash
			}
			pu.UserRecord.PasscodeHash = pu.PasscodeHash
			r.st.Users[k] = pu
		}
	}

	if len(r.st.Projects) == 0 {
		r.st.Projects["proj_default"] = protocol.ProjectRecord{
			ID: "proj_default", Slug: "main-episode", Name: "主项目 · 第一季视效成片", OwnerID: "usr_admin", CreatedAt: now,
		}
		r.st.Members = append(r.st.Members,
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_admin", Role: protocol.StudioRoleAdmin},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_director", Role: protocol.StudioRoleDirector},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_artist", Role: protocol.StudioRoleArtist},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_reviewer", Role: protocol.StudioRoleReviewer},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_viewer", Role: protocol.StudioRoleViewer},
		)
	}
}

func (r *MemoryRepository) flushLocked() {
	if r.filePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(r.filePath), 0o755)
	raw, err := json.MarshalIndent(r.st, "", "  ")
	if err != nil {
		return
	}
	tmp := r.filePath + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, r.filePath)
	}
}

func toDomainUser(pu persistedUser) protocol.UserRecord {
	u := pu.UserRecord
	u.Roles = u.EffectiveRoles()
	u.GlobalRole = u.Roles[0]
	u.PasscodeHash = pu.PasscodeHash
	return u
}

func (r *MemoryRepository) GetUserByID(_ context.Context, userID string) (protocol.UserRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	pu, ok := r.st.Users[userID]
	if !ok {
		return protocol.UserRecord{}, false, nil
	}
	return toDomainUser(pu), true, nil
}

func (r *MemoryRepository) GetUserByUsername(_ context.Context, username string) (protocol.UserRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	target := strings.ToLower(strings.TrimSpace(username))
	if target == "owner" {
		target = "admin"
	} else if target == "guest" {
		target = "viewer"
	}
	for _, pu := range r.st.Users {
		if strings.ToLower(pu.Username) == target {
			return toDomainUser(pu), true, nil
		}
	}
	return protocol.UserRecord{}, false, nil
}

func (r *MemoryRepository) SaveUser(_ context.Context, u protocol.UserRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u.Roles = u.EffectiveRoles()
	u.GlobalRole = u.Roles[0]
	for id, existing := range r.st.Users {
		if id != u.ID && strings.EqualFold(existing.Username, u.Username) {
			return errs.New(errs.CodeConflict, "用户名已存在: "+u.Username)
		}
	}
	hash := u.PasscodeHash
	if hash == "" {
		if prev, ok := r.st.Users[u.ID]; ok {
			hash = prev.PasscodeHash
		}
	}
	u.PasscodeHash = hash
	r.st.Users[u.ID] = persistedUser{UserRecord: u, PasscodeHash: hash}

	// Ensure newly created user is attached to default project so basic project queries work out of the box
	hasMember := false
	for _, m := range r.st.Members {
		if m.ProjectID == "proj_default" && m.UserID == u.ID {
			hasMember = true
			break
		}
	}
	if !hasMember {
		r.st.Members = append(r.st.Members, protocol.ProjectMember{
			ProjectID: "proj_default",
			UserID:    u.ID,
			Role:      u.GlobalRole,
		})
	}
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) DeleteUser(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.st.Users, userID)
	for sid, sess := range r.st.Sessions {
		if sess.UserID == userID {
			sess.Revoked = true
			r.st.Sessions[sid] = sess
		}
	}
	for rid, res := range r.st.Resources {
		if res.UserPermissions != nil {
			delete(res.UserPermissions, userID)
			r.st.Resources[rid] = res
		}
	}
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListUsers(_ context.Context) ([]protocol.UserRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.UserRecord, 0, len(r.st.Users))
	for _, pu := range r.st.Users {
		out = append(out, toDomainUser(pu))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

func (r *MemoryRepository) GetAuthPolicy(_ context.Context) (protocol.AuthPolicy, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p := r.st.Policy
	if p.SessionTTLDays <= 0 {
		p = DefaultStudioAuthPolicy()
	}
	return p, nil
}

func (r *MemoryRepository) SaveAuthPolicy(_ context.Context, p protocol.AuthPolicy) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Policy = p
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) SaveSession(_ context.Context, sess protocol.UserSessionRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Sessions[sess.SessionID] = sess
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) GetSession(_ context.Context, sessionID string) (protocol.UserSessionRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.st.Sessions[sessionID]
	return s, ok, nil
}

func (r *MemoryRepository) ListSessions(_ context.Context) ([]protocol.UserSessionRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.UserSessionRecord, 0, len(r.st.Sessions))
	for _, s := range r.st.Sessions {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastRenewedAt.After(out[j].LastRenewedAt) })
	return out, nil
}

func (r *MemoryRepository) UpsertPublicResource(_ context.Context, res protocol.PublicResourceRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if res.UserPermissions == nil {
		res.UserPermissions = make(map[string]protocol.ResourcePerm)
	}
	r.st.Resources[res.ID] = res
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) GetPublicResource(_ context.Context, resourceID string) (protocol.PublicResourceRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res, ok := r.st.Resources[resourceID]
	if !ok {
		return protocol.PublicResourceRecord{}, false, nil
	}
	return cloneResource(res), true, nil
}

func (r *MemoryRepository) ListPublicResources(_ context.Context) ([]protocol.PublicResourceRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.PublicResourceRecord, 0, len(r.st.Resources))
	for _, res := range r.st.Resources {
		out = append(out, cloneResource(res))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) DeletePublicResource(_ context.Context, resourceID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.st.Resources, resourceID)
	r.flushLocked()
	return nil
}

func cloneResource(src protocol.PublicResourceRecord) protocol.PublicResourceRecord {
	cp := src
	if src.UserPermissions != nil {
		cp.UserPermissions = make(map[string]protocol.ResourcePerm, len(src.UserPermissions))
		for k, v := range src.UserPermissions {
			cp.UserPermissions[k] = v
		}
	}
	if src.Files != nil {
		cp.Files = append([]protocol.ResourceFileEntry(nil), src.Files...)
	}
	return cp
}

func (r *MemoryRepository) SaveProject(_ context.Context, p protocol.ProjectRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Projects[p.ID] = p
	r.st.Members = append(r.st.Members, protocol.ProjectMember{ProjectID: p.ID, UserID: p.OwnerID, Role: protocol.StudioRoleAdmin})
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListProjectsForUser(_ context.Context, userID string, viewAll bool) ([]protocol.ProjectRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	allowed := make(map[string]bool)
	if !viewAll {
		for _, m := range r.st.Members {
			if m.UserID == userID {
				allowed[m.ProjectID] = true
			}
		}
	}
	out := make([]protocol.ProjectRecord, 0)
	for _, p := range r.st.Projects {
		if viewAll || allowed[p.ID] || p.OwnerID == userID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) SaveInvite(_ context.Context, inv studio.InviteSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Invites[inv.ID] = inv
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListActiveInvites(_ context.Context, now time.Time) ([]studio.InviteSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []studio.InviteSession
	for _, inv := range r.st.Invites {
		if now.Before(inv.ExpiresAt) && inv.UsedCount < inv.MaxUses {
			out = append(out, inv)
		}
	}
	return out, nil
}

func (r *MemoryRepository) UpdateInvite(_ context.Context, inv studio.InviteSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Invites[inv.ID] = inv
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) UpsertNode(_ context.Context, node studio.ComputeNode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Nodes[node.ID] = node
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListNodes(_ context.Context) ([]studio.ComputeNode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]studio.ComputeNode, 0, len(r.st.Nodes))
	for _, n := range r.st.Nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) GetNode(_ context.Context, nodeID string) (studio.ComputeNode, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n, ok := r.st.Nodes[nodeID]
	return n, ok, nil
}

func (r *MemoryRepository) UpsertBlobLocation(_ context.Context, req protocol.BlobAnnounceRequest, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := req.Manifest.BlobSHA256
	tb, exists := r.st.Blobs[key]
	if !exists {
		tb = studio.TrackedBlob{
			LogicalName: req.LogicalName,
			Kind:        req.Kind,
			Manifest:    req.Manifest,
			Locations:   make(map[string]studio.BlobLocation),
		}
	}
	tb.Locations[req.NodeID] = studio.BlobLocation{
		NodeID:      req.NodeID,
		P2PEndpoint: req.P2PEndpoint,
		VerifiedAt:  now,
	}
	r.st.Blobs[key] = tb
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) GetTrackedBlob(_ context.Context, sha256Hex string) (studio.TrackedBlob, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tb, ok := r.st.Blobs[sha256Hex]
	return tb, ok, nil
}

func (r *MemoryRepository) SaveAsset(_ context.Context, a protocol.AssetRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.st.Assets {
		if r.st.Assets[i].ID == a.ID {
			r.st.Assets[i] = a
			r.flushLocked()
			return nil
		}
	}
	r.st.Assets = append([]protocol.AssetRecord{a}, r.st.Assets...)
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListAssets(_ context.Context, projectID string) ([]protocol.AssetRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.AssetRecord, 0)
	for _, a := range r.st.Assets {
		if projectID == "" || a.ProjectID == projectID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (r *MemoryRepository) ToggleAssetFavorite(_ context.Context, assetID string, fav bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.st.Assets {
		if r.st.Assets[i].ID == assetID {
			r.st.Assets[i].Favorite = fav
			r.flushLocked()
			return nil
		}
	}
	return errs.New(errs.CodeNotFound, "asset not found")
}

func (r *MemoryRepository) SaveJob(_ context.Context, job protocol.JobRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.st.Jobs {
		if r.st.Jobs[i].JobID == job.JobID {
			r.st.Jobs[i] = job
			r.flushLocked()
			return nil
		}
	}
	r.st.Jobs = append([]protocol.JobRecord{job}, r.st.Jobs...)
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) GetJob(_ context.Context, jobID string) (protocol.JobRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, j := range r.st.Jobs {
		if j.JobID == jobID {
			return j, true, nil
		}
	}
	return protocol.JobRecord{}, false, nil
}

func (r *MemoryRepository) ListJobs(_ context.Context) ([]protocol.JobRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.JobRecord, len(r.st.Jobs))
	copy(out, r.st.Jobs)
	return out, nil
}

func (r *MemoryRepository) SaveBatch(_ context.Context, b protocol.BatchRunRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.st.Batches {
		if r.st.Batches[i].ID == b.ID {
			r.st.Batches[i] = b
			r.flushLocked()
			return nil
		}
	}
	r.st.Batches = append([]protocol.BatchRunRecord{b}, r.st.Batches...)
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListBatches(_ context.Context, projectID string) ([]protocol.BatchRunRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.BatchRunRecord, 0)
	for _, b := range r.st.Batches {
		if projectID == "" || b.ProjectID == projectID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (r *MemoryRepository) SavePipeline(_ context.Context, p protocol.ReviewPipelineRecord, items []protocol.ReviewItemRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Pipelines = append([]protocol.ReviewPipelineRecord{p}, r.st.Pipelines...)
	for _, it := range items {
		r.st.ReviewItems[it.ID] = it
	}
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListPipelines(_ context.Context, projectID string) ([]protocol.ReviewPipelineRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.ReviewPipelineRecord, 0)
	for _, p := range r.st.Pipelines {
		if projectID == "" || p.ProjectID == projectID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *MemoryRepository) ListReviewItems(_ context.Context, pipelineID string) ([]protocol.ReviewItemRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.ReviewItemRecord, 0)
	for _, it := range r.st.ReviewItems {
		if it.PipelineID == pipelineID {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ShotID < out[j].ShotID })
	return out, nil
}

func (r *MemoryRepository) GetReviewItem(_ context.Context, itemID string) (protocol.ReviewItemRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	it, ok := r.st.ReviewItems[itemID]
	return it, ok, nil
}

func (r *MemoryRepository) UpdateReviewItemOptimistic(_ context.Context, next protocol.ReviewItemRecord, expectedVersion int64) (protocol.ReviewItemRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.st.ReviewItems[next.ID]
	if !ok {
		return protocol.ReviewItemRecord{}, errs.New(errs.CodeNotFound, "review shot not found")
	}
	if expectedVersion > 0 && cur.Version != expectedVersion {
		return protocol.ReviewItemRecord{}, errs.New(errs.CodeConflict, "shot modified concurrently by another studio reviewer")
	}
	next.Version = cur.Version + 1
	r.st.ReviewItems[next.ID] = next
	r.flushLocked()
	return next, nil
}

func (r *MemoryRepository) SaveConversation(_ context.Context, c protocol.ChatConversationRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.st.Conversations {
		if r.st.Conversations[i].ID == c.ID {
			r.st.Conversations[i] = c
			r.flushLocked()
			return nil
		}
	}
	r.st.Conversations = append([]protocol.ChatConversationRecord{c}, r.st.Conversations...)
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListConversations(_ context.Context, projectID string) ([]protocol.ChatConversationRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.ChatConversationRecord, 0)
	for _, c := range r.st.Conversations {
		if projectID == "" || c.ProjectID == projectID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *MemoryRepository) AppendChatMessage(_ context.Context, m protocol.ChatMessageRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Messages[m.ConversationID] = append(r.st.Messages[m.ConversationID], m)
	r.flushLocked()
	return nil
}

func (r *MemoryRepository) ListChatMessages(_ context.Context, conversationID string) ([]protocol.ChatMessageRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.st.Messages[conversationID]
	out := make([]protocol.ChatMessageRecord, len(src))
	copy(out, src)
	return out, nil
}
