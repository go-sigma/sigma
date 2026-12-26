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

package filesystem

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/config"
)

func TestNew(t *testing.T) {
	var config = config.Configuration{}
	config.Storage.Filesystem.Path = t.TempDir()
	config.Storage.RootDirectory = "storage"
	root := filepath.Join(config.Storage.Filesystem.Path, config.Storage.RootDirectory)

	f := factory{}
	driver, err := f.New(&config)
	assert.NoError(t, err)
	assert.NotNil(t, driver)

	err = os.WriteFile(filepath.Join(root, "unit-test"), []byte("test"), 0600)
	assert.NoError(t, err)
	err = driver.Move(context.Background(), "unit-test", "unit-test-2")
	assert.NoError(t, err)
	_, err = os.Stat(filepath.Join(root, "unit-test"))
	assert.True(t, errors.Is(err, os.ErrNotExist))
	_, err = os.Stat(filepath.Join(root, "unit-test-2"))
	assert.NoError(t, err)
	err = driver.Delete(context.Background(), filepath.Join(root, "unit-test-2"))
	assert.NoError(t, err)

	err = os.WriteFile(filepath.Join(root, "unit-test"), []byte("test"), 0600)
	assert.NoError(t, err)
	reader, err := driver.Reader(context.Background(), "unit-test")
	assert.NoError(t, err)
	assert.NotNil(t, reader)
	dataBytes, err := io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "test", string(dataBytes))
	reader, err = driver.Reader(context.Background(), "unit-test")
	assert.NoError(t, err)
	assert.NotNil(t, reader)
	dataBytes, err = io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "test", string(dataBytes))
	reader, err = driver.Reader(context.Background(), "unit-test")
	assert.NoError(t, err)
	dataBytes, err = io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "test", string(dataBytes))
	err = driver.Delete(context.Background(), "unit-test")
	assert.NoError(t, err)

	uploadID, err := driver.CreateUploadID(context.Background(), "unit-test-path")
	assert.NoError(t, err)
	assert.NotEmpty(t, uploadID)
	tag1, err := driver.UploadPart(context.Background(), "unit-test-path", uploadID, 1, strings.NewReader("test"))
	assert.NoError(t, err)
	assert.NotEmpty(t, tag1)
	tag2, err := driver.UploadPart(context.Background(), "unit-test-path", uploadID, 2, strings.NewReader("hello"))
	assert.NoError(t, err)
	assert.NotEmpty(t, tag2)
	err = driver.CommitUpload(context.Background(), "unit-test-path", uploadID, []string{tag1, tag2})
	assert.NoError(t, err)
	reader, err = driver.Reader(context.Background(), "unit-test-path")
	assert.NoError(t, err)
	assert.NotNil(t, reader)
	dataBytes, err = io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "test"+"hello", string(dataBytes))
	err = driver.Delete(context.Background(), "unit-test-path")
	assert.NoError(t, err)

	err = driver.CommitUpload(context.Background(), "unit-test-path", uploadID, []string{tag1, tag2})
	assert.Error(t, err)
	err = os.RemoveAll(filepath.Join(root, "unit-test-path.fake"))
	assert.NoError(t, err)

	uploadID, err = driver.CreateUploadID(context.Background(), "unit-test-path")
	assert.NoError(t, err)
	assert.NotEmpty(t, uploadID)
	tag1, err = driver.UploadPart(context.Background(), "unit-test-path", uploadID, 1, strings.NewReader("test"))
	assert.NoError(t, err)
	assert.NotEmpty(t, tag1)
	err = driver.AbortUpload(context.Background(), "unit-test-path", uploadID)
	assert.NoError(t, err)

	err = driver.Upload(context.Background(), "unit-test-path", strings.NewReader("test"))
	assert.NoError(t, err)
	reader, err = driver.Reader(context.Background(), "unit-test-path")
	assert.NoError(t, err)
	assert.NotNil(t, reader)
	dataBytes, err = io.ReadAll(reader)
	assert.NoError(t, err)
	assert.Equal(t, "test", string(dataBytes))
	err = driver.Delete(context.Background(), "unit-test-path")
	assert.NoError(t, err)

	err = driver.Upload(context.Background(), "unit-test-path", nil)
	assert.Error(t, err)
}

type failingReader struct {
	data []byte
	done bool
}

func (r *failingReader) Read(p []byte) (int, error) {
	if !r.done {
		r.done = true
		return copy(p, r.data), nil
	}
	return 0, errors.New("read failed")
}

func TestUploadPartCleansUpOnCopyError(t *testing.T) {
	var config = config.Configuration{}
	config.Storage.Filesystem.Path = t.TempDir()
	config.Storage.RootDirectory = "storage"
	driver, err := factory{}.New(&config)
	require.NoError(t, err)

	uploadID, err := driver.CreateUploadID(t.Context(), "upload-path")
	require.NoError(t, err)
	_, err = driver.UploadPart(t.Context(), "upload-path", uploadID, 1, &failingReader{data: []byte("partial")})
	require.Error(t, err)

	partsDir := filepath.Join(config.Storage.Filesystem.Path, config.Storage.RootDirectory, "blob_upload_parts", uploadID)
	entries, err := os.ReadDir(partsDir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestCommitUploadTruncatesStaleFakeAndCleansUpOnError(t *testing.T) {
	var config = config.Configuration{}
	config.Storage.Filesystem.Path = t.TempDir()
	config.Storage.RootDirectory = "storage"
	root := filepath.Join(config.Storage.Filesystem.Path, config.Storage.RootDirectory)
	driver, err := factory{}.New(&config)
	require.NoError(t, err)

	uploadID, err := driver.CreateUploadID(t.Context(), "final-path")
	require.NoError(t, err)
	tag, err := driver.UploadPart(t.Context(), "final-path", uploadID, 1, strings.NewReader("short"))
	require.NoError(t, err)
	fakePath := filepath.Join(root, "final-path.fake")
	require.NoError(t, os.WriteFile(fakePath, []byte("stale-content-that-is-longer"), 0600))
	require.NoError(t, driver.CommitUpload(t.Context(), "final-path", uploadID, []string{tag}))
	data, err := os.ReadFile(filepath.Join(root, "final-path"))
	require.NoError(t, err)
	require.Equal(t, "short", string(data))

	brokenUploadID, err := driver.CreateUploadID(t.Context(), "broken-path")
	require.NoError(t, err)
	brokenFake := filepath.Join(root, "broken-path.fake")
	require.NoError(t, os.WriteFile(brokenFake, []byte("partial"), 0600))
	require.Error(t, driver.CommitUpload(t.Context(), "broken-path", brokenUploadID, []string{"missing"}))
	_, err = os.Stat(brokenFake)
	require.ErrorIs(t, err, os.ErrNotExist)
}
