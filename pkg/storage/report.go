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

package storage

import (
	"bytes"
	"context"
	"fmt"

	"github.com/go-sigma/sigma/pkg/utils/compress"
)

// UploadGzipFile gzip-compresses filename at gzip.BestSpeed and uploads it to
// storagePath. The compressed report is small, so it is buffered in memory to
// hand the storage driver a seekable reader: upload backends such as S3 must
// hash the payload and rewind the stream before sending it.
func UploadGzipFile(ctx context.Context, storageDriver StorageDriver, filename, storagePath string) error {
	if storageDriver == nil {
		return fmt.Errorf("storage driver is nil")
	}

	compressed, err := compress.Compress(filename)
	if err != nil {
		return err
	}

	return storageDriver.Upload(ctx, storagePath, bytes.NewReader(compressed))
}
