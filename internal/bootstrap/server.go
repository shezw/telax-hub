/*
   telax-hub
   internal/bootstrap/server.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-hub
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package bootstrap wires PostgreSQL/file repositories, WS multiplexers, UDP discovery, and HTTP gateways.
package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"time"

	"github.com/shezw/telax-hub/internal/application/hub"
	"github.com/shezw/telax-hub/internal/infrastructure/persistence"
	hubhttp "github.com/shezw/telax-hub/internal/interfaces/http"
	"github.com/shezw/telax-hub/internal/interfaces/udp"
	hubws "github.com/shezw/telax-hub/internal/interfaces/ws"
	"github.com/shezw/telax-proto/pairing"
)

// Options configures a bootstrapped Hub runtime instance.
type Options struct {
	HubName      string
	ListenAddr   string
	UDPAddr      string
	PublicHost   string
	PagesBaseURL string
	PostgresDSN  string
	SnapshotFile string
	StaticUIDir  string
}

// App bundles the assembled Hub service, WebSocket multiplexer, and HTTP server.
type App struct {
	Service        *hub.Service
	WSMux          *hubws.Multiplexer
	Server         *http.Server
	CertThumbprint string
	Endpoint       string
}

// NewApp wires dependencies explicitly without global singletons.
func NewApp(ctx context.Context, opts Options) (*App, error) {
	if opts.HubName == "" {
		opts.HubName = "TelaX-Studio-Hub"
	}
	if opts.ListenAddr == "" {
		opts.ListenAddr = "0.0.0.0:8788"
	}
	if opts.PagesBaseURL == "" {
		opts.PagesBaseURL = pairing.DefaultPagesBaseURL
	}
	endpoints := detectEndpoints(opts.PublicHost, opts.ListenAddr)
	sum := sha256.Sum256([]byte(opts.HubName + "|" + endpoints[0]))
	fp := hex.EncodeToString(sum[:8])

	var repo hub.Repository
	if opts.PostgresDSN != "" {
		pgRepo, err := persistence.ConnectPostgres(ctx, opts.PostgresDSN)
		if err != nil {
			return nil, err
		}
		repo = pgRepo
	} else {
		repo = persistence.NewFileRepository(opts.SnapshotFile)
	}

	svc := hub.NewService(repo, hub.Config{
		HubName:           opts.HubName,
		DefaultEndpoints:  endpoints,
		PagesBaseURL:      opts.PagesBaseURL,
		CertThumbprint:    fp,
		InviteTTL:         10 * time.Minute,
		JobLeaseTTL:       3 * time.Minute,
		MaxFailedAttempts: 5,
	})
	wsMux := hubws.NewMultiplexer(svc)
	gw := hubhttp.NewGateway(svc, wsMux, opts.StaticUIDir)

	if opts.UDPAddr != "" {
		go func() {
			_ = udp.ServeDiscovery(ctx, opts.UDPAddr, udp.Announcement{
				HubName:        opts.HubName,
				Endpoint:       endpoints[0],
				CertThumbprint: fp,
			})
		}()
	}

	// Background lease-expiry recovery loop every 15s.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				svc.DrainQueuedJobs(ctx)
			}
		}
	}()

	srv := &http.Server{
		Addr:              opts.ListenAddr,
		Handler:           gw,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return &App{
		Service:        svc,
		WSMux:          wsMux,
		Server:         srv,
		CertThumbprint: fp,
		Endpoint:       endpoints[0],
	}, nil
}

func detectEndpoints(explicitHost, listenAddr string) []string {
	if explicitHost != "" {
		return []string{explicitHost}
	}
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil || port == "" {
		port = "8788"
	}
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.IsLoopback() {
				continue
			}
			if ip4 := ipNet.IP.To4(); ip4 != nil {
				out = append(out, net.JoinHostPort(ip4.String(), port))
			}
		}
	}
	if len(out) == 0 {
		out = append(out, net.JoinHostPort("127.0.0.1", port))
	}
	return out
}
