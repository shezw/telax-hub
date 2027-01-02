/*
   telax-manager
   cmd/telax-manager/main.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shezw/telax-manager/internal/bootstrap"
	"github.com/shezw/telax-proto/autostart"
	"github.com/shezw/telax-proto/netutil"
	"github.com/shezw/telax-proto/pairing"
	"github.com/shezw/telax-proto/platform"
)

func defaultManagerDataDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dir := filepath.Join(home, ".telax", "manager")
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	return "."
}

func main() {
	if len(os.Args) == 1 {
		runGUILauncher()
		return
	}

	sub := "serve"
	args := os.Args[1:]
	if !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		args = args[1:]
	}

	switch sub {
	case "gui":
		runGUILauncher()
	case "invite":
		runInviteCLI(args)
	case "serve":
		runServeCLI(args)
	case "service":
		runServiceCLI(args)
	case "-h", "--help", "help":
		fmt.Println("TelaX Manager Server — Usage:")
		fmt.Println("  telax-manager                   Start daemon in background & open graphical Manager Console")
		fmt.Println("  telax-manager serve [flags]     Run Manager IAM/ACL/Node/Resource control plane daemon (default :8798)")
		fmt.Println("  telax-manager service <cmd>     Manage boot autostart: install | uninstall | status")
		fmt.Println("  telax-manager invite [flags]    Generate a 6-digit pairing PIN & QR in terminal")
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (expected 'gui', 'serve', 'service', or 'invite')\n", sub)
		os.Exit(2)
	}
}

func isLocalManagerAlive(port string) bool {
	c := &http.Client{Timeout: 300 * time.Millisecond}
	resp, err := c.Get("http://127.0.0.1:" + port + "/api/v1/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var env struct {
		Code string `json:"code"`
		Data struct {
			Service string `json:"service"`
		} `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&env)
	return env.Code == "OK" && (env.Data.Service == "telax-manager" || env.Data.Service == "telax-hub")
}

func runGUILauncher() {
	port := netutil.DefaultHubPort
	if !isLocalManagerAlive(port) {
		exe, err := os.Executable()
		if err == nil {
			dataDir := defaultManagerDataDir()
			logPath := filepath.Join(dataDir, "manager.log")
			_ = netutil.SpawnDetachedDaemon(exe, []string{"serve", "--headless"}, dataDir, logPath)
			for i := 0; i < 25; i++ {
				if isLocalManagerAlive(port) {
					break
				}
				time.Sleep(120 * time.Millisecond)
			}
		}
	}
	_ = netutil.OpenGUIURL("http://127.0.0.1:" + port + "/")
}

func runServiceCLI(args []string) {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	mgr, err := autostart.DefaultManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "autostart init error: %v\n", err)
		os.Exit(1)
	}
	dataDir := defaultManagerDataDir()
	var st autostart.Status
	switch action {
	case "install", "enable":
		st, err = mgr.Enable(autostart.Spec{
			ID:          "manager",
			DisplayName: "TelaX Manager Server",
			Args:        []string{"serve", "--headless"},
			WorkDir:     dataDir,
		})
	case "uninstall", "disable":
		st, err = mgr.Disable("manager")
	case "status":
		st, err = mgr.Query("manager")
	default:
		fmt.Fprintf(os.Stderr, "unknown service action %q (use install | uninstall | status)\n", action)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "service %s error: %v\n", action, err)
		os.Exit(1)
	}
	fmt.Printf("Autostart (%s): enabled=%v config=%s\n", st.Mechanism, st.Enabled, st.ConfigPath)
}

func runInviteCLI(args []string) {
	fs := flag.NewFlagSet("invite", flag.ExitOnError)
	host := fs.String("host", "", "Manager LAN host:port advertised in QR and Pages URL")
	role := fs.String("role", "node", "Target device role (node | client)")
	pages := fs.String("pages", pairing.DefaultPagesBaseURL, "GitHub Pages installer URL")
	uses := fs.Int("uses", 20, "Maximum devices allowed on this 6-digit PIN")
	ttlHours := fs.Int("ttl-hours", 24, "PIN validity duration in hours")
	_ = fs.Parse(args)

	dataDir := defaultManagerDataDir()
	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, bootstrap.Options{
		PublicHost:   *host,
		PagesBaseURL: *pages,
		DataDir:      dataDir,
		SnapshotFile: filepath.Join(dataDir, "manager_state.json"),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap error: %v\n", err)
		os.Exit(1)
	}
	bundle, err := app.Service.CreateInviteWithTTL(ctx, platform.ComponentRole(*role), nil, *uses, time.Duration(*ttlHours)*time.Hour)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	printInviteBanner(bundle.PINDisplay, string(bundle.Role), bundle.PagesURL, bundle.TerminalQR)
}

func runServeCLI(args []string) {
	dataDir := defaultManagerDataDir()
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "0.0.0.0:"+netutil.DefaultHubPort, "HTTP/WS listen address")
	udpAddr := fs.String("udp-addr", ":"+netutil.DefaultHubUDPPort, "LAN UDP auto-discovery listen address (empty to disable)")
	host := fs.String("host", "", "Advertised LAN host:port for onboarding QR")
	pages := fs.String("pages", pairing.DefaultPagesBaseURL, "GitHub Pages installer URL")
	name := fs.String("name", "TelaX-Manager", "TelaX Manager display name")
	pgDSN := fs.String("db-dsn", os.Getenv("TELAX_PG_DSN"), "PostgreSQL DSN (uses snapshot file when unset)")
	snapFile := fs.String("state-file", filepath.Join(dataDir, "manager_state.json"), "Local snapshot persistence file when PostgreSQL DSN is unset")
	uiDir := fs.String("ui-dir", "", "Unused compatibility flag (Manager uses dedicated embedded Admin UI)")
	headless := fs.Bool("headless", false, "Run silently as background daemon without printing terminal QR banner")
	_ = fs.Parse(args)

	if isLocalManagerAlive(netutil.DefaultHubPort) && strings.HasSuffix(*addr, ":"+netutil.DefaultHubPort) {
		if !*headless {
			fmt.Printf("TelaX Manager is already running on %s -> http://127.0.0.1:%s/\n", *addr, netutil.DefaultHubPort)
		}
		return
	}

	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, bootstrap.Options{
		HubName:      *name,
		ListenAddr:   *addr,
		UDPAddr:      *udpAddr,
		PublicHost:   *host,
		PagesBaseURL: *pages,
		PostgresDSN:  *pgDSN,
		SnapshotFile: *snapFile,
		DataDir:      dataDir,
		StaticUIDir:  *uiDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap error: %v\n", err)
		os.Exit(1)
	}
	bundle, err := app.Service.CreateInvite(ctx, platform.RoleNode, nil, 25)
	if err == nil && !*headless {
		printInviteBanner(bundle.PINDisplay, string(bundle.Role), bundle.PagesURL, bundle.TerminalQR)
	}
	fmt.Printf("TelaX Manager listening on %s (Admin Console: http://127.0.0.1:%s/)\n", *addr, netutil.DefaultHubPort)
	if err := app.Server.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "server stopped: %v\n", err)
		os.Exit(1)
	}
}

func printInviteBanner(pinDisplay, role, pagesURL, termQR string) {
	fmt.Println("================================================================")
	fmt.Printf("  TELAX MANAGER // ONBOARDING INVITE (%s)\n", strings.ToUpper(role))
	fmt.Printf("  6-DIGIT PIN  : %s  (Valid 24h · Refreshable in Manager UI)\n", pinDisplay)
	fmt.Printf("  INSTALL LINK : %s\n", pagesURL)
	fmt.Println("----------------------------------------------------------------")
	fmt.Print(termQR)
	fmt.Println("================================================================")
}
