/*
   telax-hub
   internal/application/hub/usecase_test.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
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

	"github.com/shezw/telax-manager/internal/application/hub"
	"github.com/shezw/telax-manager/internal/infrastructure/persistence"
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
		JobLeaseTTL:       2 * time.Minute,
		MaxFailedAttempts: 3,
	})
}

func TestPairingP2PSchedulingAndRBACReviewLock(t *testing.T) {
	ctx := context.Background()
	svc := newTestService()

	inv, err := svc.CreateInvite(ctx, platform.RoleNode, nil, 1)
	if err != nil {
		t.Fatalf("CreateInvite error: %v", err)
	}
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

	// Register two online nodes: Win-5060Ti + Linux-4090
	inv2, _ := svc.CreateInvite(ctx, platform.RoleNode, nil, 3)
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
	nodeB, err := svc.ExchangeInvite(ctx, protocol.PairExchangeRequest{
		PIN:  inv2.PIN,
		Role: "node",
		OS:   "linux",
		Arch: "x64",
		NodeSpec: &protocol.NodeRegistration{
			Name:           "Linux-4090",
			P2PEndpoint:    "http://192.168.100.97:8790",
			SeedingEnabled: true,
			SeedingQuotaGB: 4096,
			Capabilities:   []string{"tela_h3_video"},
			GPUs:           []protocol.GPUDevice{{Index: 0, Name: "RTX 4090", Backend: "cuda", VRAMTotalMB: 24576, VRAMFreeMB: 23000}},
		},
	})
	if err != nil {
		t.Fatalf("ExchangeInvite nodeB failed: %v", err)
	}

	// CAS CheckBlobs + AnnounceBlob + LocateBlob
	mf, _ := cas.BuildManifest(bytes.NewReader([]byte("simulated-model-weights-stream")), 16)
	chkBefore, _ := svc.CheckBlobs(ctx, []string{mf.BlobSHA256})
	if len(chkBefore.Missing) != 1 {
		t.Fatalf("expected missing blob before announce")
	}
	if err := svc.AnnounceBlob(ctx, protocol.BlobAnnounceRequest{
		NodeID:      nodeA.DeviceID,
		Kind:        "model",
		LogicalName: "minimax_h3_video_int8.safetensors",
		Manifest:    mf,
	}); err != nil {
		t.Fatalf("AnnounceBlob failed: %v", err)
	}
	chkAfter, _ := svc.CheckBlobs(ctx, []string{mf.BlobSHA256})
	if len(chkAfter.Existing) != 1 {
		t.Fatalf("expected existing blob after announce")
	}

	// Multi-node sharded batch submission: 4 shots across 2 nodes -> 2 jobs each!
	batchRec, err := svc.SubmitShardedBatch(ctx, protocol.StudioRoleArtist, protocol.BatchCreateRequest{
		ProjectID:      "proj_default",
		Name:           "EP01-Swap-Sharded",
		Scene:          "video_swap",
		RequiredCaps:   []string{"tela_h3_video"},
		MinVRAMMB:      12000,
		PromptTemplate: "Cinematic ${a} character in ${b}",
		InputFiles:     []string{"s1_hero_rain.mp4", "s2_villain_neon.mp4", "s3_guard_dawn.mp4", "s4_pilot_dusk.mp4"},
	})
	if err != nil || batchRec.TotalItems != 4 {
		t.Fatalf("SubmitShardedBatch failed: %v %+v", err, batchRec)
	}

	// Simulate NodeB sudden disconnect -> its 2 leased jobs must fail-over automatically to NodeA!
	svc.MarkNodeOffline(ctx, nodeB.DeviceID)
	jobs, _ := svc.ListJobs(ctx)
	for _, j := range jobs {
		if j.AssignedNodeID != nodeA.DeviceID {
			t.Fatalf("expected job %s to fail-over onto surviving nodeA (%s), got %s", j.JobID, nodeA.DeviceID, j.AssignedNodeID)
		}
	}

	// Complete first job and verify ABCD Review + Director Lock + Optimistic Concurrency!
	asset, err := svc.CompleteJob(ctx, protocol.JobCompletePayload{
		JobID:       batchRec.JobIDs[0],
		NodeID:      nodeA.DeviceID,
		LogicalName: "shot_001.mp4",
		Command:     "tela render --scene video_swap",
		RawBlob: protocol.BlobAnnounceRequest{
			NodeID:      nodeA.DeviceID,
			Kind:        "media",
			LogicalName: "shot_001.mp4",
			Manifest:    mf,
		},
		Meta: protocol.MediaMeta{Kind: "video", Width: 1280, Height: 720, DurationSec: 5.0, FPS: 24, FastStart: true},
	})
	if err != nil || asset.StreamURL == "" {
		t.Fatalf("CompleteJob failed: %v %+v", err, asset)
	}

	pipe, items, err := svc.CreateReviewPipeline(ctx, "proj_default", "EP01 初审", "", []string{asset.ID})
	if err != nil || len(items) != 1 {
		t.Fatalf("CreateReviewPipeline failed: %v", err)
	}
	lockTrue := true
	// Artist trying to set A_LOCKED must be forbidden!
	if _, err := svc.GradeReviewShot(ctx, protocol.StudioRoleArtist, items[0].ID, protocol.GradeShotRequest{
		Grade:          "A",
		LockByDirector: &lockTrue,
	}); err == nil {
		t.Fatalf("expected artist to be forbidden from setting A_LOCKED")
	}

	// Director locks shot as A_LOCKED (version 1 -> 2).
	lockedItem, err := svc.GradeReviewShot(ctx, protocol.StudioRoleDirector, items[0].ID, protocol.GradeShotRequest{
		Grade:           "A",
		Note:            "导演定稿通过",
		LockByDirector:  &lockTrue,
		ExpectedVersion: 1,
	})
	if err != nil || !lockedItem.LockedByDirector || lockedItem.Version != 2 {
		t.Fatalf("director lock failed: %v %+v", err, lockedItem)
	}

	// Artist trying to overwrite a director-locked shot must be forbidden!
	if _, err := svc.GradeReviewShot(ctx, protocol.StudioRoleArtist, items[0].ID, protocol.GradeShotRequest{
		Grade: "C",
		Note:  "我想重抽",
	}); err == nil {
		t.Fatalf("expected artist modification of A_LOCKED shot to be rejected")
	}

	// Stale optimistic version from another director session must raise CodeConflict!
	if _, err := svc.GradeReviewShot(ctx, protocol.StudioRoleDirector, items[0].ID, protocol.GradeShotRequest{
		Grade:           "B",
		ExpectedVersion: 1,
	}); !errors.As(err, &appErr) || appErr.Code != errs.CodeConflict {
		t.Fatalf("expected optimistic lock CodeConflict, got: %v", err)
	}

	report, err := svc.ExportReviewAgentReport(ctx, pipe.ID)
	if err != nil || report == "" {
		t.Fatalf("ExportReviewAgentReport failed: %v", err)
	}
}
