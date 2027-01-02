<!--
    telax-manager
    README.md    2027-01-01
     ______     __  __     ______     ______     __     __
    /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
    \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
     \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
      \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

    @link    : https://github.com/shezw/telax-manager
    @author  : shezw
    @email   : hello@shezw.com
-->

# telax-manager

Studio Governance Control Plane, Multi-Identity IAM Authority, Per-User Public Resource ACL Manager, and Compute Fleet Scheduler for **TelaX Studio v2.0**.

## Quick Commands

```sh
# Double-click / zero-flag launch: starts background daemon & opens graphical Manager Console (:8798)
telax-manager

# Start headless daemon on :8798 (with UDP :8799 LAN discovery)
go run ./cmd/telax-manager serve --addr 0.0.0.0:8798

# Manage OS boot autostart
telax-manager service install
```
