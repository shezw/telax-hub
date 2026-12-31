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

// Package bootstrap wires repositories, application services, and protocol gateways for telax-hub.
package bootstrap

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"time"

	"github.com/shezw/telax-hub/internal/application/hub"
	"github.com/shezw/telax-hub/internal/infrastructure/persistence"
	hubhttp "github.com/shezw/telax-hub/internal/interfaces/http"
	"github.com/shezw/telax-proto/pairing"
)

// Options configures a bootstrapped Hub runtime instance.
type Options struct {
	HubName      string
	ListenAddr   string
	PublicHost   string
	PagesBaseURL string
}

// App bundles the assembled Hub service and HTTP server.
type App struct {
	Service *hub.Service
	Server  *http.Server
}

// NewApp wires dependencies explicitly without global singletons.
func NewApp(opts Options) *App {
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

	repo := persistence.NewMemoryRepository()
	svc := hub.NewService(repo, hub.Config{
		HubName:           opts.HubName,
		DefaultEndpoints:  endpoints,
		PagesBaseURL:      opts.PagesBaseURL,
		CertThumbprint:    fp,
		InviteTTL:         10 * time.Minute,
		MaxFailedAttempts: 5,
	})
	gw := hubhttp.NewGateway(svc)

	srv := &http.Server{
		Addr:              opts.ListenAddr,
		Handler:           gw,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return &App{Service: svc, Server: srv}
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
