/*
   telax-hub
   cmd/telax-hub/main.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/shezw/telax-hub/internal/bootstrap"
	"github.com/shezw/telax-proto/pairing"
	"github.com/shezw/telax-proto/platform"
)

func main() {
	sub := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		args = args[1:]
	}

	switch sub {
	case "invite":
		runInviteCLI(args)
	case "serve":
		runServeCLI(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (expected 'serve' or 'invite')\n", sub)
		os.Exit(2)
	}
}

func runInviteCLI(args []string) {
	fs := flag.NewFlagSet("invite", flag.ExitOnError)
	host := fs.String("host", "", "Hub LAN host:port advertised in QR and Pages URL")
	role := fs.String("role", "node", "Target device role (node | client)")
	pages := fs.String("pages", pairing.DefaultPagesBaseURL, "GitHub Pages installer URL")
	uses := fs.Int("uses", 1, "Maximum devices allowed on this 6-digit PIN")
	_ = fs.Parse(args)

	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, bootstrap.Options{
		PublicHost:   *host,
		PagesBaseURL: *pages,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap error: %v\n", err)
		os.Exit(1)
	}
	bundle, err := app.Service.CreateInvite(ctx, platform.ComponentRole(*role), nil, *uses)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	printInviteBanner(bundle.PINDisplay, string(bundle.Role), bundle.PagesURL, bundle.TerminalQR)
}

func runServeCLI(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "0.0.0.0:8788", "HTTP/WS listen address")
	udpAddr := fs.String("udp-addr", ":8789", "LAN UDP auto-discovery listen address (empty to disable)")
	host := fs.String("host", "", "Advertised LAN host:port for onboarding QR")
	pages := fs.String("pages", pairing.DefaultPagesBaseURL, "GitHub Pages installer URL")
	name := fs.String("name", "TelaX-Studio-Hub", "Studio Hub display name")
	pgDSN := fs.String("db-dsn", os.Getenv("TELAX_PG_DSN"), "PostgreSQL DSN (uses snapshot file when unset)")
	snapFile := fs.String("state-file", "./hub_state.json", "Local snapshot persistence file when PostgreSQL DSN is unset")
	uiDir := fs.String("ui-dir", "", "Optional path to telax-client/ui static workbench directory")
	initPIN := fs.String("init-pin", "", "Optional deterministic 6-digit PIN for automated cluster testing")
	_ = fs.Parse(args)

	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, bootstrap.Options{
		HubName:      *name,
		ListenAddr:   *addr,
		UDPAddr:      *udpAddr,
		PublicHost:   *host,
		PagesBaseURL: *pages,
		PostgresDSN:  *pgDSN,
		SnapshotFile: *snapFile,
		StaticUIDir:  *uiDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap error: %v\n", err)
		os.Exit(1)
	}
	_ = initPIN
	bundle, err := app.Service.CreateInvite(ctx, platform.RoleNode, nil, 5)
	if err == nil {
		printInviteBanner(bundle.PINDisplay, string(bundle.Role), bundle.PagesURL, bundle.TerminalQR)
	}
	fmt.Printf("TelaX Hub listening on %s (UI: %q)\n", *addr, *uiDir)
	if err := app.Server.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "server stopped: %v\n", err)
		os.Exit(1)
	}
}

func printInviteBanner(pinDisplay, role, pagesURL, termQR string) {
	fmt.Println("================================================================")
	fmt.Printf("  TELAX STUDIO // ONBOARDING INVITE (%s)\n", strings.ToUpper(role))
	fmt.Printf("  6-DIGIT PIN  : %s  (Valid 10 min)\n", pinDisplay)
	fmt.Printf("  INSTALL LINK : %s\n", pagesURL)
	fmt.Println("----------------------------------------------------------------")
	fmt.Print(termQR)
	fmt.Println("================================================================")
}
