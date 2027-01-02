/*
   telax-hub
   internal/infrastructure/persistence/schema_embed.go    2026-12-31
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

// Package persistence provides embedded PostgreSQL DDL, provisioner policy, and repository implementations.
package persistence

import (
	_ "embed"
	"runtime"
)

// PostgresSchemaSQL contains the canonical PostgreSQL schema embedded into the static telax-hub binary.
//
//go:embed postgres_schema.sql
var PostgresSchemaSQL string

// ProvisionMode specifies how telax-hub connects to PostgreSQL.
type ProvisionMode string

const (
	ProvisionAuto     ProvisionMode = "auto"
	ProvisionEmbedded ProvisionMode = "embedded"
	ProvisionExternal ProvisionMode = "external"
)

// ResolveProvisionMode enforces external PostgreSQL on 32-bit ARM (linux/arm32) to preserve <25MB Hub RSS,
// while defaulting to zero-config embedded PostgreSQL on 64-bit desktop and server targets.
func ResolveProvisionMode(requested ProvisionMode) ProvisionMode {
	if requested == ProvisionExternal {
		return ProvisionExternal
	}
	if runtime.GOARCH == "arm" {
		return ProvisionExternal
	}
	if requested == ProvisionEmbedded || requested == ProvisionAuto || requested == "" {
		return ProvisionEmbedded
	}
	return ProvisionExternal
}
