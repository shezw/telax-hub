/*
   telax-hub
   internal/domain/studio/entity.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package studio contains pure domain entities and scheduling/pairing invariants for TelaX Hub.
package studio

import (
	"time"

	"github.com/shezw/telax-proto/cas"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

// InviteSession represents a time-bounded, brute-force-protected 6-digit pairing session.
type InviteSession struct {
	ID             string
	PIN            string
	Role           platform.ComponentRole
	CertThumbprint string
	MaxUses        int
	UsedCount      int
	FailedAttempts int
	MaxFailures    int
	ExpiresAt      time.Time
	CreatedAt      time.Time
}

// VerifyAndConsume checks TTL, lockout count, usage quota, and PIN match, updating counters in place.
func (s *InviteSession) VerifyAndConsume(candidatePIN string, now time.Time) error {
	if now.After(s.ExpiresAt) {
		return errs.New(errs.CodePairingExpired, "6-digit pairing code has expired")
	}
	if s.FailedAttempts >= s.MaxFailures {
		return errs.New(errs.CodePairingLocked, "pairing session locked after repeated failed attempts")
	}
	if s.UsedCount >= s.MaxUses {
		return errs.New(errs.CodePairingExpired, "pairing code usage limit reached")
	}
	if s.PIN != candidatePIN {
		s.FailedAttempts++
		if s.FailedAttempts >= s.MaxFailures {
			return errs.New(errs.CodePairingLocked, "pairing session locked after maximum failed attempts")
		}
		return errs.New(errs.CodeUnauthorized, "invalid 6-digit pairing code")
	}
	s.UsedCount++
	return nil
}

// ComputeNode models a registered GPU worker and optional LAN P2P seeder in the studio fleet.
type ComputeNode struct {
	ID             string
	Name           string
	OS             string
	Arch           string
	P2PEndpoint    string
	SeedingEnabled bool
	SeedingQuotaGB int64
	Capabilities   []string
	GPUs           []protocol.GPUDevice
	ActiveJobs     int
	Online         bool
	LastSeenAt     time.Time
}

// Supports checks whether the node satisfies all required capability tags and minimum VRAM threshold.
func (n ComputeNode) Supports(requiredCaps []string, minVRAMMB int64) bool {
	if !n.Online {
		return false
	}
	capSet := make(map[string]struct{}, len(n.Capabilities))
	for _, c := range n.Capabilities {
		capSet[c] = struct{}{}
	}
	for _, req := range requiredCaps {
		if _, ok := capSet[req]; !ok {
			return false
		}
	}
	if minVRAMMB <= 0 {
		return true
	}
	for _, g := range n.GPUs {
		if g.VRAMTotalMB >= minVRAMMB {
			return true
		}
	}
	return false
}

// MaxFreeVRAMMB returns the largest free VRAM pool across GPUs on this node.
func (n ComputeNode) MaxFreeVRAMMB() int64 {
	var best int64
	for _, g := range n.GPUs {
		if g.VRAMFreeMB > best {
			best = g.VRAMFreeMB
		}
	}
	return best
}

// TrackedBlob stores P2P chunk metadata and seeder node locations without storing payload bytes on Hub.
type TrackedBlob struct {
	LogicalName string
	Kind        string
	Manifest    cas.Manifest
	Locations   map[string]BlobLocation // keyed by NodeID
}

// BlobLocation records one seeder node's endpoint for a content-addressed blob.
type BlobLocation struct {
	NodeID      string
	P2PEndpoint string
	VerifiedAt  time.Time
}
