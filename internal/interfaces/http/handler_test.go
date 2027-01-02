/*
   telax-manager
   internal/interfaces/http/handler_test.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shezw/telax-manager/internal/bootstrap"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

func TestDownloadMirrorRedirectAndLocalServe(t *testing.T) {
	tmp := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	app, err := bootstrap.NewApp(context.Background(), bootstrap.Options{
		HubName:      "TestManager",
		ListenAddr:   "127.0.0.1:0",
		SnapshotFile: filepath.Join(tmp, "manager_state.json"),
	})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	reqBad := httptest.NewRequest(http.MethodGet, "/dl/evil.sh", nil)
	recBad := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid artifact, got %d", recBad.Code)
	}

	reqRedir := httptest.NewRequest(http.MethodGet, "/dl/telax-manager-macos-arm64.dmg", nil)
	recRedir := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(recRedir, reqRedir)
	if recRedir.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", recRedir.Code)
	}

	if err := os.MkdirAll(filepath.Join(tmp, "dist"), 0o755); err != nil {
		t.Fatalf("mkdir dist: %v", err)
	}
	payload := []byte("MOCK_MACOS_DMG_BINARY")
	if err := os.WriteFile(filepath.Join(tmp, "dist", "telax-client-macos-arm64.dmg"), payload, 0o644); err != nil {
		t.Fatalf("write dist file: %v", err)
	}
	reqLocal := httptest.NewRequest(http.MethodGet, "/dl/telax-client-macos-arm64.dmg", nil)
	recLocal := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK || recLocal.Body.String() != string(payload) {
		t.Fatalf("expected 200 local cached artifact, got %d", recLocal.Code)
	}
}

func TestIAMMultiRole30DayAutoRenewPerUserACLsAndNodeCeiling(t *testing.T) {
	tmp := t.TempDir()
	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, bootstrap.Options{
		HubName:      "Studio-Manager-V2",
		ListenAddr:   "127.0.0.1:0",
		SnapshotFile: filepath.Join(tmp, "manager_state.json"),
	})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	h := app.Server.Handler

	doJSON := func(method, path, token string, body any, out any) (int, errs.Envelope) {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var env errs.Envelope
		_ = json.NewDecoder(rec.Body).Decode(&env)
		if out != nil && env.Data != nil {
			raw, _ := json.Marshal(env.Data)
			_ = json.Unmarshal(raw, out)
		}
		return rec.Code, env
	}

	// 1. Client self-registers a new account ("alice") -> receives 30-day keep-alive session
	var regSess protocol.AuthSessionResponse
	code, env := doJSON(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username":     "alice",
		"display_name": "Alice Compositor",
		"password":     "alice-pass-2027",
		"device_name":  "MacBook-Pro-M4",
	}, &regSess)
	if code != http.StatusOK || regSess.TTLDays != 30 || regSess.AccessToken == "" {
		t.Fatalf("register alice failed: HTTP %d %+v", code, env)
	}

	// 2. Admin logs in & assigns Alice multiple identities: ["artist", "director"]
	var adminSess protocol.AuthSessionResponse
	code, env = doJSON(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "admin",
		"password": "telax123",
	}, &adminSess)
	if code != http.StatusOK || adminSess.AccessToken == "" {
		t.Fatalf("admin login failed: HTTP %d %+v", code, env)
	}

	code, env = doJSON(http.MethodPost, "/api/v1/admin/users", adminSess.AccessToken, map[string]any{
		"id":           regSess.User.ID,
		"username":     "alice",
		"display_name": "Alice Lead Director+Artist",
		"roles":        []string{"artist", "director"},
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("admin multi-role update failed: HTTP %d %+v", code, env)
	}

	// 3. Renew Alice's 30-day session -> must extend TTL and reflect new multi-role identities immediately!
	var renewed protocol.AuthSessionResponse
	code, env = doJSON(http.MethodPost, "/api/v1/auth/renew", regSess.AccessToken, nil, &renewed)
	if code != http.StatusOK || len(renewed.User.Roles) != 2 {
		t.Fatalf("30-day session renewal failed to pick up multi-role update: HTTP %d %+v", code, renewed)
	}

	// 4. Spin up a simulated Node P2P + Dir server and pair Node with 2 resource directories:
	//    - dir_ro (MaxPermission: read_download) -> READ-ONLY physical ceiling
	//    - dir_rw (MaxPermission: full) -> Admin/authorized read-write-delete
	nodeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/p2p/dirs/dir_ro/files" && r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(errs.Envelope{Code: errs.CodeNodeCeilingBlocked, Msg: "node physical readonly ceiling"})
			return
		}
		_ = json.NewEncoder(w).Encode(errs.Envelope{Code: errs.CodeOK, Msg: "ok", Data: map[string]any{"ok": true}})
	}))
	defer nodeSrv.Close()

	inv, _ := app.Service.CreateInvite(ctx, platform.RoleNode, nil, 2)
	pairResp, err := app.Service.ExchangeInvite(ctx, protocol.PairExchangeRequest{
		PIN:  inv.PIN,
		Role: "node",
		OS:   "linux",
		Arch: "x64",
		NodeSpec: &protocol.NodeRegistration{
			Name:         "RTX-5090-Node",
			P2PEndpoint:  nodeSrv.URL,
			InstallDir:   "/opt/telax/install",
			DownloadDir:  "/data/telax/downloads",
			Capabilities: []string{"tela_h3_video"},
			GPUs:         []protocol.GPUDevice{{Index: 0, Name: "RTX 5090", Backend: "cuda", VRAMTotalMB: 32768, VRAMFreeMB: 30000}},
			Metrics: protocol.ComputeMetrics{
				ComputeTypes:      []string{"cuda_accel", "video_dit"},
				PrimaryBackend:    "cuda",
				FP16TFLOPS:        104.8,
				INT8TOPS:          419.2,
				MaxConcurrentJobs: 4,
				ComputeScore:      2950,
			},
			ResourceDirs: []protocol.NodeResourceDir{
				{
					ID:            "dir_ro",
					Name:          "共享基础模型库(节点只读)",
					Path:          "/mnt/models_ro",
					Category:      "models",
					MaxPermission: protocol.PermReadDownload,
					Enabled:       true,
					FileCount:     1,
					Files:         []protocol.ResourceFileEntry{{Name: "h3-base.safetensors", SizeBytes: 1024, ModifiedAt: time.Now().UTC()}},
				},
				{
					ID:            "dir_rw",
					Name:          "公共工程素材库(节点可读写删)",
					Path:          "/mnt/assets_rw",
					Category:      "footage",
					MaxPermission: protocol.PermFull,
					Enabled:       true,
					FileCount:     1,
					Files:         []protocol.ResourceFileEntry{{Name: "draft.mp4", SizeBytes: 2048, ModifiedAt: time.Now().UTC()}},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("node pair failed: %v", err)
	}
	roResID := "res_" + pairResp.DeviceID + "_dir_ro"
	rwResID := "res_" + pairResp.DeviceID + "_dir_rw"

	// 5. EVEN Manager Admin CANNOT delete files inside dir_ro (NodeMaxPerm == read_download)!
	code, env = doJSON(http.MethodDelete, "/api/v1/resources/files?resource_id="+roResID+"&name=h3-base.safetensors", adminSess.AccessToken, nil, nil)
	if code != http.StatusForbidden || env.Code != errs.CodeNodeCeilingBlocked {
		t.Fatalf("CRITICAL: expected Manager Admin delete on readonly node dir to fail with 403 NODE_CEILING_BLOCKED, got HTTP %d %+v", code, env)
	}

	// 6. Manager Admin manually configures per-user permissions on rwResID:
	//    - viewer -> PermNone (invisible!)
	//    - alice  -> PermReadWrite (can upload, CANNOT delete!)
	var viewerSess protocol.AuthSessionResponse
	_, _ = doJSON(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "viewer", "password": "telax123"}, &viewerSess)

	code, env = doJSON(http.MethodPost, "/api/v1/admin/resources/acl", adminSess.AccessToken, map[string]any{
		"resource_id": rwResID,
		"user_permissions": map[string]string{
			viewerSess.User.ID: "none",
			renewed.User.ID:    "read_write",
		},
	}, nil)
	if code != http.StatusOK {
		t.Fatalf("configure resource ACL failed: HTTP %d %+v", code, env)
	}

	// Viewer lists resources -> rwResID must be hidden!
	var viewerRes []protocol.PublicResourceRecord
	code, _ = doJSON(http.MethodGet, "/api/v1/resources", viewerSess.AccessToken, nil, &viewerRes)
	if code != http.StatusOK || len(viewerRes) != 1 || viewerRes[0].ID != roResID {
		t.Fatalf("expected viewer to only see roResID (rwResID hidden by none ACL), got %+v", viewerRes)
	}

	// Viewer tries to submit a render job -> 403 FORBIDDEN with structured required_action!
	code, env = doJSON(http.MethodPost, "/api/v1/jobs", viewerSess.AccessToken, protocol.JobSubmitRequest{Scene: "video_swap"}, nil)
	if code != http.StatusForbidden || env.Code != errs.CodeForbidden {
		t.Fatalf("expected viewer job submission to be rejected with 403 FORBIDDEN, got HTTP %d %+v", code, env)
	}

	// Alice (granted read_write on rwResID) can upload, CANNOT delete; Admin CAN delete on rwResID!
	code, env = doJSON(http.MethodPost, "/api/v1/resources/upload?resource_id="+rwResID+"&name=alice_new.png", renewed.AccessToken, "rawbytes", nil)
	if code != http.StatusOK {
		t.Fatalf("expected Alice (read_write) upload on rwResID to succeed, got HTTP %d %+v", code, env)
	}
	code, env = doJSON(http.MethodDelete, "/api/v1/resources/files?resource_id="+rwResID+"&name=draft.mp4", renewed.AccessToken, nil, nil)
	if code != http.StatusForbidden || env.Code != errs.CodeForbidden {
		t.Fatalf("expected Alice (read_write) delete on rwResID to be forbidden, got HTTP %d %+v", code, env)
	}
	code, env = doJSON(http.MethodDelete, "/api/v1/resources/files?resource_id="+rwResID+"&name=draft.mp4", adminSess.AccessToken, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("expected Admin delete on rwResID (NodeMaxPerm=full) to succeed, got HTTP %d %+v", code, env)
	}
}
