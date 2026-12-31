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
	"sort"
	"sync"
	"time"

	"github.com/shezw/telax-hub/internal/domain/studio"
	"github.com/shezw/telax-proto/protocol"
)

// MemoryRepository provides a thread-safe in-memory Repository implementation for standalone boot and unit tests.
type MemoryRepository struct {
	mu      sync.RWMutex
	invites map[string]studio.InviteSession
	nodes   map[string]studio.ComputeNode
	blobs   map[string]studio.TrackedBlob
	jobs    []protocol.JobRecord
}

// NewMemoryRepository allocates an empty thread-safe repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		invites: make(map[string]studio.InviteSession),
		nodes:   make(map[string]studio.ComputeNode),
		blobs:   make(map[string]studio.TrackedBlob),
	}
}

// SaveInvite stores a new pairing invite session.
func (r *MemoryRepository) SaveInvite(_ context.Context, inv studio.InviteSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.invites[inv.ID] = inv
	return nil
}

// ListActiveInvites returns non-expired invite sessions.
func (r *MemoryRepository) ListActiveInvites(_ context.Context, now time.Time) ([]studio.InviteSession, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []studio.InviteSession
	for _, inv := range r.invites {
		if now.Before(inv.ExpiresAt) && inv.UsedCount < inv.MaxUses {
			out = append(out, inv)
		}
	}
	return out, nil
}

// UpdateInvite updates usage and failed-attempt counters for an existing invite.
func (r *MemoryRepository) UpdateInvite(_ context.Context, inv studio.InviteSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.invites[inv.ID] = inv
	return nil
}

// UpsertNode inserts or updates a compute node record.
func (r *MemoryRepository) UpsertNode(_ context.Context, node studio.ComputeNode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nodes[node.ID] = node
	return nil
}

// ListNodes returns all registered compute nodes sorted by ID.
func (r *MemoryRepository) ListNodes(_ context.Context) ([]studio.ComputeNode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]studio.ComputeNode, 0, len(r.nodes))
	for _, n := range r.nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// GetNode fetches a single compute node by ID.
func (r *MemoryRepository) GetNode(_ context.Context, nodeID string) (studio.ComputeNode, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n, ok := r.nodes[nodeID]
	return n, ok, nil
}

// UpsertBlobLocation records a seeder node and chunk manifest in Hub's zero-storage P2P tracker.
func (r *MemoryRepository) UpsertBlobLocation(_ context.Context, req protocol.BlobAnnounceRequest, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := req.Manifest.BlobSHA256
	tb, exists := r.blobs[key]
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
	r.blobs[key] = tb
	return nil
}

// GetTrackedBlob retrieves chunk metadata and seeder endpoints for a SHA-256 digest.
func (r *MemoryRepository) GetTrackedBlob(_ context.Context, sha256Hex string) (studio.TrackedBlob, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tb, ok := r.blobs[sha256Hex]
	return tb, ok, nil
}

// SaveJob appends a scheduled job record.
func (r *MemoryRepository) SaveJob(_ context.Context, job protocol.JobRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs = append([]protocol.JobRecord{job}, r.jobs...)
	return nil
}

// ListJobs returns a snapshot of scheduled jobs.
func (r *MemoryRepository) ListJobs(_ context.Context) ([]protocol.JobRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]protocol.JobRecord, len(r.jobs))
	copy(out, r.jobs)
	return out, nil
}
