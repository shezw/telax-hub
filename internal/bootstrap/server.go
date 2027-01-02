/*
   telax-manager
   internal/bootstrap/server.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package bootstrap wires PostgreSQL/file repositories, WS multiplexers, UDP discovery, and HTTP gateways for TelaX Manager.
package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"time"

	"github.com/shezw/telax-manager/internal/application/hub"
	"github.com/shezw/telax-manager/internal/infrastructure/persistence"
	hubhttp "github.com/shezw/telax-manager/internal/interfaces/http"
	"github.com/shezw/telax-manager/internal/interfaces/udp"
	hubws "github.com/shezw/telax-manager/internal/interfaces/ws"
	"github.com/shezw/telax-proto/netutil"
	"github.com/shezw/telax-proto/pairing"
)

// Options configures a bootstrapped TelaX Manager runtime instance.
type Options struct {
	HubName      string
	ListenAddr   string
	UDPAddr      string
	PublicHost   string
	PagesBaseURL string
	PostgresDSN  string
	SnapshotFile string
	DataDir      string
	StaticUIDir  string
}

// App bundles the assembled Manager service, WebSocket multiplexer, and HTTP server.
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
		opts.HubName = "TelaX-Manager"
	}
	if opts.ListenAddr == "" {
		opts.ListenAddr = "0.0.0.0:" + netutil.DefaultHubPort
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
		InviteTTL:         24 * time.Hour,
		JobLeaseTTL:       3 * time.Minute,
		MaxFailedAttempts: 10,
	})
	wsMux := hubws.NewMultiplexer(svc)
	gw := hubhttp.NewGateway(svc, wsMux, opts.StaticUIDir, opts.DataDir)

	if opts.UDPAddr != "" {
		go func() {
			_ = udp.ServeDiscovery(ctx, opts.UDPAddr, udp.Announcement{
				HubName:        opts.HubName,
				Endpoint:       endpoints[0],
				CertThumbprint: fp,
			})
		}()
	}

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
		port = netutil.DefaultHubPort
	}
	var out []string
	for _, ip := range netutil.DetectLANIPv4s() {
		out = append(out, net.JoinHostPort(ip, port))
	}
	if len(out) == 0 {
		out = append(out, net.JoinHostPort("127.0.0.1", port))
	}
	return out
}
