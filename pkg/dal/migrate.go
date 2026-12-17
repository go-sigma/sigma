// Copyright 2023 sigma
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package dal

import (
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/pressly/goose/v3"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
)

//go:embed migrations/mysql/*.sql
var mysqlFS embed.FS

//go:embed migrations/postgresql/*.sql
var postgresqlFS embed.FS

//go:embed migrations/sqlite3/*.sql
var sqliteFS embed.FS

//go:embed migrations/turso/*.sql
var tursoFS embed.FS

func migrationSource(databaseType enums.Database) (embed.FS, string, string, error) {
	switch databaseType {
	case enums.DatabaseMysql:
		return mysqlFS, "migrations/mysql", "mysql", nil
	case enums.DatabasePostgresql:
		return postgresqlFS, "migrations/postgresql", "postgres", nil
	case enums.DatabaseSqlite3:
		return sqliteFS, "migrations/sqlite3", "sqlite3", nil
	case enums.DatabaseTurso:
		return tursoFS, "migrations/turso", "sqlite3", nil
	default:
		return embed.FS{}, "", "", fmt.Errorf("unknown database type: %s", databaseType)
	}
}

// latestMigrationVersion returns the highest migration version embedded for the database type.
func latestMigrationVersion(databaseType enums.Database) (int64, error) {
	fs, dir, _, err := migrationSource(databaseType)
	if err != nil {
		return 0, err
	}
	entries, err := fs.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("read migrations failed: %v", err)
	}
	var latest int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		prefix, _, ok := strings.Cut(entry.Name(), "_")
		if !ok {
			continue
		}
		version, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			continue
		}
		latest = max(latest, version)
	}
	if latest == 0 {
		return 0, fmt.Errorf("no migrations found for database type: %s", databaseType)
	}
	return latest, nil
}

// MigrateDatabase migrates the database to the latest version
func MigrateDatabase(config *config.Configuration, rawDB *sql.DB) error {
	fs, dir, dialect, err := migrationSource(config.Database.Type)
	if err != nil {
		return err
	}

	goose.SetBaseFS(fs)
	if err := goose.SetDialect(dialect); err != nil {
		return fmt.Errorf("set migrate dialect failed: %v", err)
	}

	if err := goose.Up(rawDB, dir); err != nil {
		return fmt.Errorf("migrate up failed: %v", err)
	}

	version, err := goose.GetDBVersion(rawDB)
	if err != nil {
		return fmt.Errorf("get migrate version failed: %v", err)
	}
	slog.Info("migrate database succeed", "version", version)
	return nil
}
