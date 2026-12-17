// Copyright 2026 sigma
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
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/api/enums"
)

func TestLatestMigrationVersion(t *testing.T) {
	for _, databaseType := range []enums.Database{
		enums.DatabaseMysql,
		enums.DatabasePostgresql,
		enums.DatabaseSqlite3,
		enums.DatabaseTurso,
	} {
		version, err := latestMigrationVersion(databaseType)
		require.NoError(t, err, databaseType)
		require.GreaterOrEqual(t, version, int64(1), databaseType)
	}
}
