/*
   telax-manager
   internal/domain/studio/entity.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package studio contains pure domain entities and scheduling, pairing, and resource ACL invariants for TelaX Manager.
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
	ID             string                 `json:"id"`
	PIN            string                 `json:"pin"`
	Role           platform.ComponentRole `json:"role"`
	CertThumbprint string                 `json:"cert_thumbprint"`
	MaxUses        int                    `json:"max_uses"`
	UsedCount      int                    `json:"used_count"`
	FailedAttempts int                    `json:"failed_attempts"`
	MaxFailures    int                    `json:"max_failures"`
	ExpiresAt      time.Time              `json:"expires_at"`
	CreatedAt      time.Time              `json:"created_at"`
}

// VerifyAndConsume checks TTL, lockout count, usage quota, and PIN match, updating counters in place.
func (s *InviteSession) VerifyAndConsume(candidatePIN string, now time.Time) error {
	if now.After(s.ExpiresAt) {
		return errs.New(errs.CodePairingExpired, "6位配对口令已过期")
	}
	if s.FailedAttempts >= s.MaxFailures {
		return errs.New(errs.CodePairingLocked, "配对口令错误次数超限，当前口令已锁定")
	}
	if s.UsedCount >= s.MaxUses {
		return errs.New(errs.CodePairingExpired, "6位配对口令使用次数已达上限")
	}
	if s.PIN != candidatePIN {
		s.FailedAttempts++
		if s.FailedAttempts >= s.MaxFailures {
			return errs.New(errs.CodePairingLocked, "配对口令错误次数超限，当前口令已锁定")
		}
		return errs.New(errs.CodeUnauthorized, "6位配对口令不正确")
	}
	s.UsedCount++
	return nil
}

// ComputeNode models a registered GPU worker, quantitative compute metrics, and directory ceilings in the studio fleet.
type ComputeNode struct {
	ID             string                     `json:"id"`
	Name           string                     `json:"name"`
	OS             string                     `json:"os"`
	Arch           string                     `json:"arch"`
	P2PEndpoint    string                     `json:"p2p_endpoint"`
	InstallDir     string                     `json:"install_dir"`
	DownloadDir    string                     `json:"download_dir"`
	SeedingEnabled bool                       `json:"seeding_enabled"`
	SeedingQuotaGB int64                      `json:"seeding_quota_gb"`
	Capabilities   []string                   `json:"capabilities"`
	InstalledPacks []string                   `json:"installed_packs"`
	GPUs           []protocol.GPUDevice       `json:"gpus"`
	Metrics        protocol.ComputeMetrics    `json:"metrics"`
	ResourceDirs   []protocol.NodeResourceDir `json:"resource_dirs"`
	ActiveJobs     int                        `json:"active_jobs"`
	Online         bool                       `json:"online"`
	LastSeenAt     time.Time                  `json:"last_seen_at"`
}

// Supports checks whether the node satisfies required capability tags, concurrency limits, and minimum VRAM threshold.
func (n ComputeNode) Supports(requiredCaps []string, minVRAMMB int64) bool {
	if !n.Online {
		return false
	}
	if n.Metrics.MaxConcurrentJobs > 0 && n.ActiveJobs >= n.Metrics.MaxConcurrentJobs {
		return false
	}
	capSet := make(map[string]struct{}, len(n.Capabilities)+len(n.Metrics.ComputeTypes))
	for _, c := range n.Capabilities {
		capSet[c] = struct{}{}
	}
	for _, ct := range n.Metrics.ComputeTypes {
		capSet[ct] = struct{}{}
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

// ResolveResourcePermission evaluates a user's Manager ACL grant and caps it by the Node's physical MaxPermission ceiling.
func ResolveResourcePermission(
	res protocol.PublicResourceRecord,
	userID string,
	hasResourceManagePrivilege bool,
) (effective protocol.ResourcePerm, granted protocol.ResourcePerm, cappedByNode bool) {
	nodeMax := protocol.NormalizeResourcePerm(res.NodeMaxPerm, protocol.PermReadDownload)
	if res.UserPermissions != nil {
		if explicit, ok := res.UserPermissions[userID]; ok {
			granted = protocol.NormalizeResourcePerm(explicit, protocol.PermNone)
			effective = protocol.MinResourcePerm(granted, nodeMax)
			return effective, granted, granted.Rank() > nodeMax.Rank()
		}
	}
	if hasResourceManagePrivilege {
		granted = protocol.PermFull
	} else {
		granted = protocol.NormalizeResourcePerm(res.DefaultUserPerm, protocol.PermBrowse)
	}
	effective = protocol.MinResourcePerm(granted, nodeMax)
	return effective, granted, granted.Rank() > nodeMax.Rank()
}

// TrackedBlob stores P2P chunk metadata and seeder node locations without storing payload bytes on Manager.
type TrackedBlob struct {
	LogicalName string                  `json:"logical_name"`
	Kind        string                  `json:"kind"`
	Manifest    cas.Manifest            `json:"manifest"`
	Locations   map[string]BlobLocation `json:"locations"`
}

// BlobLocation records one seeder node's endpoint for a content-addressed blob.
type BlobLocation struct {
	NodeID      string    `json:"node_id"`
	P2PEndpoint string    `json:"p2p_endpoint"`
	VerifiedAt  time.Time `json:"verified_at"`
}
