package postgres

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"golang-blockchain/migrations"
)

// MigrateNode runs embedded node ledger migrations idempotently against databaseURL.
func MigrateNode(databaseURL string) error {
	return runMigrations(migrations.NodeFS, "node", databaseURL)
}

// MigrateAPI runs embedded API off-chain migrations idempotently against databaseURL.
func MigrateAPI(databaseURL string) error {
	return runMigrations(migrations.APIFS, "api", databaseURL)
}

func runMigrations(fsys fs.FS, dir, databaseURL string) error {
	srcDriver, err := iofs.New(fsys, dir)
	if err != nil {
		return fmt.Errorf("create iofs migration source %q: %w", dir, err)
	}

	migrateURL := toPGX5Scheme(databaseURL)
	m, err := migrate.NewWithSourceInstance("iofs", srcDriver, migrateURL)
	if err != nil {
		return fmt.Errorf("init migrate instance for %q: %w", dir, err)
	}
	defer func() {
		_, _ = m.Close()
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply %q migrations: %w", dir, err)
	}
	return nil
}

func toPGX5Scheme(databaseURL string) string {
	switch {
	case strings.HasPrefix(databaseURL, "postgres://"):
		return "pgx5://" + strings.TrimPrefix(databaseURL, "postgres://")
	case strings.HasPrefix(databaseURL, "postgresql://"):
		return "pgx5://" + strings.TrimPrefix(databaseURL, "postgresql://")
	default:
		return databaseURL
	}
}
