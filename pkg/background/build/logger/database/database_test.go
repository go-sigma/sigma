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

package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-sigma/sigma/pkg/dal/query"
	repobuildermocks "github.com/go-sigma/sigma/pkg/dal/repository/builder/mocks"
	"github.com/go-sigma/sigma/pkg/testkit"
)

func TestWriterCloseWritesCompleteGzip(t *testing.T) {
	require.NotNil(t, testkit.InitRepository(t))
	ctrl := gomock.NewController(t)
	repoBuilder := repobuildermocks.NewMockBuilder(ctrl)
	var stored []byte
	repoBuilder.EXPECT().
		UpdateRunner(gomock.Any(), "builder", "runner", gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, updates map[string]any) error {
			stored = updates[query.BuilderRunner.Log.ColumnName().String()].([]byte)
			return nil
		})

	writer := (&database{repoBuilder: repoBuilder}).Write("builder", "runner")
	_, err := writer.Write([]byte("build log line\n"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	reader, err := gzip.NewReader(bytes.NewReader(stored))
	require.NoError(t, err)
	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "build log line\n", string(got))
}
