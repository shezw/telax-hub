/*
   telax-hub
   internal/infrastructure/persistence/memory_repo.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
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
	"sync"
	"time"

	"github.com/shezw/telax-hub/internal/domain/studio"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/protocol"
)

type snapshotState struct {
	Users         map[string]protocol.UserRecord          `json:"users"`
	Projects      map[string]protocol.ProjectRecord       `json:"projects"`
	Members       []protocol.ProjectMember                `json:"members"`
	Invites       map[string]studio.InviteSession         `json:"invites"`
	Nodes         map[string]studio.ComputeNode           `json:"nodes"`
	Blobs         map[string]studio.TrackedBlob           `json:"blobs"`
	Assets        []protocol.AssetRecord                  `json:"assets"`
	Jobs          []protocol.JobRecord                    `json:"jobs"`
	Batches       []protocol.BatchRunRecord               `json:"batches"`
	Pipelines     []protocol.ReviewPipelineRecord         `json:"pipelines"`
	ReviewItems   map[string]protocol.ReviewItemRecord    `json:"review_items"`
	Conversations []protocol.ChatConversationRecord       `json:"conversations"`
	Messages      map[string][]protocol.ChatMessageRecord `json:"messages"`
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
			Users:       make(map[string]protocol.UserRecord),
			Projects:    make(map[string]protocol.ProjectRecord),
			Invites:     make(map[string]studio.InviteSession),
			Nodes:       make(map[string]studio.ComputeNode),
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
	r.seedDefaults()
	return r
}

func (r *MemoryRepository) seedDefaults() {
	now := time.Now().UTC()
	if len(r.st.Users) == 0 {
		defaults := []protocol.UserRecord{
			{ID: "usr_owner", Username: "owner", DisplayName: "Studio Owner", GlobalRole: protocol.StudioRoleOwner, CreatedAt: now},
			{ID: "usr_director", Username: "director", DisplayName: "Lead Director", GlobalRole: protocol.StudioRoleDirector, CreatedAt: now},
			{ID: "usr_artist", Username: "artist", DisplayName: "VFX / 3D Artist", GlobalRole: protocol.StudioRoleArtist, CreatedAt: now},
			{ID: "usr_reviewer", Username: "reviewer", DisplayName: "QA Reviewer", GlobalRole: protocol.StudioRoleReviewer, CreatedAt: now},
			{ID: "usr_guest", Username: "guest", DisplayName: "External Vendor", GlobalRole: protocol.StudioRoleGuest, CreatedAt: now},
		}
		for _, u := range defaults {
			r.st.Users[u.ID] = u
		}
	}
	if len(r.st.Projects) == 0 {
		r.st.Projects["proj_default"] = protocol.ProjectRecord{
			ID: "proj_default", Slug: "main-episode", Name: "主项目 · 第一季视效成片", OwnerID: "usr_owner", CreatedAt: now,
		}
		r.st.Members = append(r.st.Members,
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_owner", Role: protocol.StudioRoleOwner},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_director", Role: protocol.StudioRoleDirector},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_artist", Role: protocol.StudioRoleArtist},
			protocol.ProjectMember{ProjectID: "proj_default", UserID: "usr_reviewer", Role: protocol.StudioRoleReviewer},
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
	if os.WriteFile(tmp, raw, 0o644) == nil {
		_ = os.Rename(tmp, r.filePath)
	}
}

func (r *MemoryRepository) GetUserByUsername(_ context.Context, username string) (protocol.UserRecord, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.st.Users {
		if u.Username == username {
			return u, true, nil
		}
	}
	return protocol.UserRecord{}, false, nil
}

func (r *MemoryRepository) ListUsers(_ context.Context) ([]protocol.UserRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.UserRecord, 0, len(r.st.Users))
	for _, u := range r.st.Users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

func (r *MemoryRepository) SaveProject(_ context.Context, p protocol.ProjectRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.st.Projects[p.ID] = p
	r.st.Members = append(r.st.Members, protocol.ProjectMember{ProjectID: p.ID, UserID: p.OwnerID, Role: protocol.StudioRoleOwner})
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
