/*
   telax-hub
   internal/interfaces/http/handler_test.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/shezw/telax-hub/internal/bootstrap"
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
		HubName:      "TestHub",
		ListenAddr:   "127.0.0.1:0",
		SnapshotFile: filepath.Join(tmp, "hub_state.json"),
	})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	// 1. Invalid artifact name rejected with 400
	reqBad := httptest.NewRequest(http.MethodGet, "/dl/evil.sh", nil)
	recBad := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid artifact, got %d", recBad.Code)
	}

	// 2. Uncached valid artifact redirects (307) to GitHub Release
	reqRedir := httptest.NewRequest(http.MethodGet, "/dl/telax-node-windows-x64.exe", nil)
	recRedir := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(recRedir, reqRedir)
	if recRedir.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", recRedir.Code)
	}
	if loc := recRedir.Header().Get("Location"); loc != "https://github.com/shezw/telax/releases/latest/download/telax-node-windows-x64.exe" {
		t.Fatalf("unexpected redirect location %q", loc)
	}

	// 3. Cached local ./dist/<artifact> served directly with 200 & attachment header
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
	if recLocal.Code != http.StatusOK {
		t.Fatalf("expected 200 for local cached artifact, got %d", recLocal.Code)
	}
	if recLocal.Body.String() != string(payload) {
		t.Fatalf("unexpected body %q", recLocal.Body.String())
	}
}
