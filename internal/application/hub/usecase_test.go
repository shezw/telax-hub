/*
   telax-hub
   internal/application/hub/usecase_test.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

package hub_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shezw/telax-hub/internal/application/hub"
	"github.com/shezw/telax-hub/internal/infrastructure/persistence"
	"github.com/shezw/telax-proto/cas"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

func newTestService() *hub.Service {
	repo := persistence.NewMemoryRepository()
	return hub.NewService(repo, hub.Config{
		HubName:           "Studio-Alpha",
		DefaultEndpoints:  []string{"192.168.100.10:8788"},
		CertThumbprint:    "9c4e2a1b8f00d1e2",
		InviteTTL:         10 * time.Minute,
		MaxFailedAttempts: 3,
	})
}

func TestPairingLockoutAndSuccess(t *testing.T) {
	ctx := context.Background()
	svc := newTestService()

	inv, err := svc.CreateInvite(ctx, platform.RoleNode, nil, 1)
	if err != nil {
		t.Fatalf("CreateInvite error: %v", err)
	}
	if inv.PixelSVGQR == "" || inv.TerminalQR == "" {
		t.Fatalf("expected non-empty SVG and Terminal QR codes")
	}

	// Exhaust 3 wrong PIN attempts -> must lock session against brute force.
	wrongPIN := "000000"
	if inv.PIN == wrongPIN {
		wrongPIN = "999999"
	}
	for i := 0; i < 3; i++ {
		_, err = svc.ExchangeInvite(ctx, protocol.PairExchangeRequest{
			PIN:        wrongPIN,
			Role:       "node",
			DeviceName: "Attacker",
			OS:         "linux",
			Arch:       "x64",
		})
	}
	var appErr *errs.AppError
	if !errors.As(err, &appErr) || appErr.Code != errs.CodePairingLocked {
		t.Fatalf("expected CodePairingLocked after max failures, got: %v", err)
	}

	// Mint a fresh invite and register a real Windows x64 seeder node + Linux x64 compute node.
	inv2, _ := svc.CreateInvite(ctx, platform.RoleNode, nil, 2)
	nodeA, err := svc.ExchangeInvite(ctx, protocol.PairExchangeRequest{
		PIN:  inv2.PINDisplay,
		Role: "node",
		OS:   "windows",
		Arch: "x64",
		NodeSpec: &protocol.NodeRegistration{
			Name:           "Win-5060Ti-Seeder",
			P2PEndpoint:    "http://192.168.100.96:8790",
			SeedingEnabled: true,
			SeedingQuotaGB: 2048,
			Capabilities:   []string{"tela_h3_video", "mesh3d_hy3d"},
			GPUs:           []protocol.GPUDevice{{Index: 0, Name: "RTX 5060 Ti", Backend: "cuda", VRAMTotalMB: 16384, VRAMFreeMB: 15200}},
		},
	})
	if err != nil {
		t.Fatalf("ExchangeInvite nodeA failed: %v", err)
	}

	// Announce a shared checkpoint blob on NodeA (Hub stores 0 model bytes, only manifest + seeder location).
	mf, err := cas.BuildManifest(bytes.NewReader([]byte("simulated-model-weights-stream")), 16)
	if err != nil {
		t.Fatalf("BuildManifest failed: %v", err)
	}
	if err := svc.AnnounceBlob(ctx, protocol.BlobAnnounceRequest{
		NodeID:      nodeA.DeviceID,
		Kind:        "model",
		LogicalName: "minimax_h3_video_int8.safetensors",
		Manifest:    mf,
	}); err != nil {
		t.Fatalf("AnnounceBlob failed: %v", err)
	}

	located, err := svc.LocateBlob(ctx, mf.BlobSHA256)
	if err != nil {
		t.Fatalf("LocateBlob failed: %v", err)
	}
	if len(located.Peers) != 1 || located.Peers[0].P2PEndpoint != "http://192.168.100.96:8790" {
		t.Fatalf("unexpected P2P locate peers: %+v", located.Peers)
	}

	// Schedule a 3D mesh job requiring mesh3d_hy3d + 16GB VRAM -> must route to NodeA.
	job, err := svc.SubmitJob(ctx, protocol.JobSubmitRequest{
		ProjectID:    "proj_mv",
		Scene:        "mesh_3d",
		RequiredCaps: []string{"mesh3d_hy3d"},
		MinVRAMMB:    16000,
	})
	if err != nil {
		t.Fatalf("SubmitJob failed: %v", err)
	}
	if job.AssignedNodeID != nodeA.DeviceID {
		t.Fatalf("job routed to %s, want %s", job.AssignedNodeID, nodeA.DeviceID)
	}
}
