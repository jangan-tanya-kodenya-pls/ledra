package migrations

import "embed"

// NodeFS embeds SQL migrations for blockchain node ledgers.
//
//go:embed node/*.sql
var NodeFS embed.FS

// APIFS embeds SQL migrations for the off-chain API gateway database.
//
//go:embed api/*.sql
var APIFS embed.FS
