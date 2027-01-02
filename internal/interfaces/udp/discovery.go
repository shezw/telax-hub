/*
   telax-hub
   internal/interfaces/udp/discovery.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package udp provides a zero-config LAN broadcast responder for TelaX Hub discovery on UDP :8789.
package udp

import (
	"context"
	"encoding/json"
	"net"
	"strings"
)

const DiscoveryProbeMagic = "TELAX_DISCOVER_V1"

// Announcement is returned over UDP to clients scanning the local studio subnet.
type Announcement struct {
	HubName        string `json:"hub_name"`
	Endpoint       string `json:"endpoint"`
	CertThumbprint string `json:"cert_thumbprint"`
}

// ServeDiscovery listens on listenAddr (e.g. ":8789") and replies to TELAX_DISCOVER_V1 probes until ctx ends.
func ServeDiscovery(ctx context.Context, listenAddr string, ann Announcement) error {
	pc, err := net.ListenPacket("udp4", listenAddr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = pc.Close()
	}()

	replyBytes, _ := json.Marshal(ann)
	buf := make([]byte, 512)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return nil
		}
		if strings.TrimSpace(string(buf[:n])) == DiscoveryProbeMagic {
			_, _ = pc.WriteTo(replyBytes, addr)
		}
	}
}
