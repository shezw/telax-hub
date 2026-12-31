<!--
    telax-hub
    README.md    2026-12-31
     ______     __  __     ______     ______     __     __
    /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
    \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
     \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
      \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

    @link    : https://github.com/shezw/telax-hub
    @author  : shezw
    @email   : hello@shezw.com
-->

# telax-hub

Studio Control Plane, RBAC Authority, Capability-Aware GPU Fleet Scheduler, and Zero-Disk P2P Blob Tracker for **TelaX Studio**.

## Supported Server Targets (`CGO_ENABLED=0`)

- `windows/amd64` (`win-x64`)
- `darwin/arm64` (`macos-arm64`)
- `linux/amd64` (`linux-x64`)
- `linux/arm64` (`linux-arm64`)
- `linux/arm` `GOARM=7` (`linux-arm32` — automatically defaults to external/system PostgreSQL to keep Hub RSS `< 25 MB`)

## Quick Commands

```sh
# Print a 6-digit pairing PIN, personalized GitHub Pages link, and terminal QR code
go run ./cmd/telax-hub invite --host 192.168.100.10:8788 --role node

# Start the TelaX Studio Hub HTTP/API control plane
go run ./cmd/telax-hub serve --addr 0.0.0.0:8788
```
