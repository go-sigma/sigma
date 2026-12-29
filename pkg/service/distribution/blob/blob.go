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

package blob

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"
	"go.uber.org/dig"
	"gorm.io/gorm"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/dal/query"
	reponamespace "github.com/go-sigma/sigma/pkg/dal/repository/namespace"
	reporegistry "github.com/go-sigma/sigma/pkg/dal/repository/registry"
	"github.com/go-sigma/sigma/pkg/distribution/clients"
	"github.com/go-sigma/sigma/pkg/server/errcode"
	svcproxy "github.com/go-sigma/sigma/pkg/service/proxy"
	"github.com/go-sigma/sigma/pkg/storage"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

//go:generate go tool mockgen -mock_names Service=MockDistributionBlobService -destination=mocks/blob_mocks.go -package=mocks github.com/go-sigma/sigma/pkg/service/distribution/blob Service

// Service encapsulates distribution blob business logic.
type Service interface {
	// GetNamespaceByName gets a namespace by name (used by handler for auth check).
	GetNamespaceByName(ctx context.Context, name string) (*models.Namespace, error)
	// DeleteBlob deletes a blob (includes: find blob, check deletable, delete from DB).
	DeleteBlob(ctx context.Context, namespaceID string, digestStr string, userID string) error
	// HeadBlob gets blob metadata without content.
	HeadBlob(ctx context.Context, namespaceID string, digestStr string, requestMethod string, requestPath string) (*models.Blob, error)
	// GetBlob gets blob metadata and content reader.
	// Returns (reader, blob, redirectURL, error). If redirectURL is non-empty,
	// the handler should issue an HTTP redirect instead of streaming the reader.
	GetBlob(ctx context.Context, namespaceID string, digestStr string, requestMethod string, requestPath string) (io.ReadCloser, *models.Blob, string, error)
}

type service struct {
	dig.In

	Config       *config.Configuration
	RepoBlob     reporegistry.Blob
	RepoNs       reponamespace.Namespace
	RepoRegistry reporegistry.Repository
	QuotaUsage   reporegistry.QuotaUsage
	Storage      storage.StorageDriver
	ProxySvc     svcproxy.Service `optional:"true"`
}

func NewService(params service) Service {
	return &params
}

func (s *service) resolveProxy(ctx context.Context, namespaceID, requestPath string) (*config.ConfigurationProxy, string, error) {
	if s.ProxySvc != nil {
		repository, suffix := "", requestPath
		if before, after, ok := strings.Cut(requestPath, "/blobs/"); ok {
			repository = strings.TrimPrefix(before, "/v2/")
			suffix = "/blobs/" + after
		}
		resolved, err := s.ProxySvc.Resolve(ctx, namespaceID, repository)
		if err != nil {
			return nil, "", err
		}
		if resolved != nil {
			return resolved.Config, "/v2/" + resolved.RemoteRepository + suffix, nil
		}
	}
	if s.Config != nil && s.Config.Proxy.Enabled {
		return &s.Config.Proxy, requestPath, nil
	}
	return nil, "", nil
}

func (s *service) newProxyClient(ctx context.Context, proxyConfig *config.ConfigurationProxy) (clients.Clients, error) {
	cfgCopy := *s.Config
	cfgCopy.Proxy = *proxyConfig
	return clients.NewClientsFactory().New(ctx, &cfgCopy)
}

// checkGlobalAdmission performs a non-authoritative global capacity check
// before proxying a blob. The authoritative reservation happens with the blob
// row insert after the object is uploaded.
func (s *service) checkGlobalAdmission(ctx context.Context, delta int64) error {
	if delta <= 0 || s.QuotaUsage == nil || s.Config == nil {
		return nil
	}
	capacity := s.Config.Storage.Capacity.Bytes()
	if capacity <= 0 {
		return nil
	}
	current, err := s.QuotaUsage.GetGlobal(ctx)
	if err != nil {
		return err
	}
	if current+delta > capacity {
		return errcode.GenDSErrCodeStorageCapacityExceed(current, capacity, delta)
	}
	return nil
}

// GetNamespaceByName gets a namespace by name.
func (s *service) GetNamespaceByName(ctx context.Context, name string) (*models.Namespace, error) {
	return s.RepoNs.GetByName(ctx, name)
}

// DeleteBlob deletes a blob (includes: find blob, check deletable, delete from DB).
func (s *service) DeleteBlob(ctx context.Context, namespaceID string, digestStr string, userID string) error {
	blobObj, err := s.RepoBlob.FindByDigest(ctx, digestStr)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.Error("blob not found", "err", err, "digest", digestStr)
			return errcode.DSErrCodeBlobUnknown
		}
		slog.Error("find blob failed", "err", err, "digest", digestStr)
		return errcode.DSErrCodeUnknown
	}
	result, err := s.RepoBlob.FindAssociateWithArtifact(ctx, []string{string(blobObj.ID)})
	if err != nil {
		slog.Error("find associate with artifact failed", "err", err, "digest", digestStr)
		return errcode.DSErrCodeUnknown
	}
	if len(result) > 0 {
		slog.Error("blob associate with artifact", "digest", digestStr)
		return errcode.DSErrCodeBlobAssociated
	}
	dgest, err := digest.Parse(digestStr)
	if err != nil {
		slog.Error("parse digest failed", "err", err, "digest", digestStr)
		return errcode.DSErrCodeDigestInvalid
	}
	// Delete the physical object first, then remove the DB row and release the
	// global capacity in one transaction. The old implementation only
	// soft-deleted the row, which leaked the object because blob GC only scans
	// live rows.
	if err = s.Storage.Delete(ctx, utils.GenBlobPathByDigest(dgest)); err != nil {
		slog.Error("delete blob object failed", "err", err, "digest", digestStr)
		return errcode.DSErrCodeUnknown
	}
	err = query.Q.Transaction(func(tx *query.Query) error {
		if err := reporegistry.NewBlob(tx).DeleteByID(ctx, string(blobObj.ID)); err != nil {
			return err
		}
		return reporegistry.NewQuotaUsage(tx).ReleaseGlobal(ctx, blobObj.Size)
	})
	if err != nil {
		slog.Error("delete blob failed", "err", err, "digest", digestStr)
		return errcode.DSErrCodeUnknown
	}
	return nil
}

// HeadBlob gets blob metadata without content.
func (s *service) HeadBlob(ctx context.Context, namespaceID string, digestStr string, requestMethod string, requestPath string) (*models.Blob, error) {
	blobObj, err := s.RepoBlob.FindByDigest(ctx, digestStr)
	if err != nil {
		proxyConfig, proxyPath := (*config.ConfigurationProxy)(nil), requestPath
		if errors.Is(err, gorm.ErrRecordNotFound) {
			proxyConfig, proxyPath, err = s.resolveProxy(ctx, namespaceID, requestPath)
			if err != nil {
				slog.Error("resolve proxy target failed", "err", err, "digest", digestStr)
				if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
					return nil, e
				}
				return nil, errcode.DSErrCodeUnknown
			}
		}
		if proxyConfig != nil {
			cli, newErr := s.newProxyClient(ctx, proxyConfig)
			if newErr != nil {
				slog.Error("new proxy server failed", "err", newErr, "digest", digestStr)
				return nil, errcode.DSErrCodeUnknown
			}
			statusCode, header, _, reqErr := cli.DoRequest(ctx, requestMethod, proxyPath, nil)
			if reqErr != nil {
				slog.Error("request proxy server failed", "err", reqErr, "digest", digestStr)
				return nil, errcode.DSErrCodeUnknown
			}
			if statusCode != http.StatusOK {
				slog.Error("request proxy server failed", "statusCode", statusCode, "digest", digestStr)
				return nil, errcode.DSErrCodeUnknown
			}
			contentLength, err := strconv.ParseInt(header.Get(consts.HeaderContentLength), 10, 64)
			if err != nil {
				slog.Error("parse content length failed", "err", err, "digest", digestStr)
				return nil, errcode.DSErrCodeUnknown
			}
			return &models.Blob{
				ID:          ulid.NewString(),
				Digest:      digestStr,
				Size:        contentLength,
				ContentType: header.Get(consts.HeaderContentType),
			}, nil
		}
		slog.Error("check blob exist failed", "err", err, "digest", digestStr)
		return nil, errcode.DSErrCodeBlobUnknown
	}
	return blobObj, nil
}

// GetBlob gets blob metadata and content reader.
func (s *service) GetBlob(ctx context.Context, namespaceID string, digestStr string, requestMethod string, requestPath string) (io.ReadCloser, *models.Blob, string, error) {
	dgest, err := digest.Parse(digestStr)
	if err != nil {
		slog.Error("parse digest failed", "err", err, "digest", digestStr)
		return nil, nil, "", errcode.DSErrCodeDigestInvalid
	}

	blob, err := s.RepoBlob.FindByDigest(ctx, digestStr)
	if err != nil {
		proxyConfig, proxyPath := (*config.ConfigurationProxy)(nil), requestPath
		if errors.Is(err, gorm.ErrRecordNotFound) {
			proxyConfig, proxyPath, err = s.resolveProxy(ctx, namespaceID, requestPath)
			if err != nil {
				slog.Error("resolve proxy target failed", "err", err, "digest", digestStr)
				if e, ok := errcode.AsType[errcode.ErrCode](err); ok {
					return nil, nil, "", e
				}
				return nil, nil, "", errcode.DSErrCodeUnknown
			}
		}
		if proxyConfig != nil {
			cli, newErr := s.newProxyClient(ctx, proxyConfig)
			if newErr != nil {
				slog.Error("new proxy server failed", "err", newErr, "digest", digestStr)
				return nil, nil, "", errcode.DSErrCodeUnknown
			}
			statusCode, header, bodyReader, reqErr := cli.DoRequest(ctx, requestMethod, proxyPath, nil)
			if reqErr != nil {
				slog.Error("request proxy server failed", "err", reqErr, "digest", digestStr)
				return nil, nil, "", errcode.DSErrCodeUnknown
			}
			if statusCode != http.StatusOK {
				slog.Error("request proxy server failed", "statusCode", statusCode, "digest", digestStr)
				return nil, nil, "", errcode.DSErrCodeUnknown
			}
			contentType := header.Get(consts.HeaderContentType)
			if err := validateProxyResponseDigest(header, dgest); err != nil {
				slog.Error("proxy blob response digest mismatch", "err", err, "digest", digestStr)
				_ = bodyReader.Close()
				return nil, nil, "", err
			}
			blobSize, err := strconv.ParseInt(header.Get(consts.HeaderContentLength), 10, 64)
			if err != nil {
				slog.Error("parse content length failed", "err", err, "digest", digestStr)
				return nil, nil, "", errcode.DSErrCodeUnknown
			}
			slog.Info("proxy blob", "digest", digestStr, "length", blobSize)
			if admissionErr := s.checkGlobalAdmission(ctx, blobSize); admissionErr != nil {
				_ = bodyReader.Close()
				return nil, nil, "", admissionErr
			}
			pipeReader, pipeWriter := io.Pipe()
			newBodyReader := io.TeeReader(bodyReader, pipeWriter)
			uploadCtx, cancelUpload := context.WithCancel(context.WithoutCancel(ctx))
			go func() {
				defer cancelUpload()
				s.cacheProxyBlob(uploadCtx, dgest, digestStr, blobSize, contentType, pipeReader)
			}()
			blob = &models.Blob{
				ID:          ulid.NewString(),
				Digest:      digestStr,
				Size:        blobSize,
				ContentType: contentType,
			}
			return &proxyReadCloser{
				Reader:     newBodyReader,
				body:       bodyReader,
				pipeWriter: pipeWriter,
				cancel:     cancelUpload,
				size:       blobSize,
			}, blob, "", nil
		}
		slog.Error("check blob exist failed", "err", err, "digest", digestStr)
		return nil, nil, "", errcode.DSErrCodeBlobUnknown
	}

	if s.Config.Storage.Redirect && s.Config.Storage.Type != enums.StorageTypeFilesystem {
		redirectUrl, err := s.Storage.Redirect(ctx, utils.GenBlobPathByDigest(dgest))
		if err != nil {
			slog.Error("get blob redirect url failed", "err", err, "digest", digestStr)
			return nil, nil, "", errcode.DSErrCodeUnknown
		}
		return nil, blob, redirectUrl, nil
	}

	reader, err := s.Storage.Reader(ctx, utils.GenBlobPathByDigest(dgest))
	if err != nil {
		slog.Error("get blob reader failed", "err", err, "digest", digestStr)
		return nil, nil, "", errcode.DSErrCodeUnknown
	}
	return reader, blob, "", nil
}

// validateProxyResponseDigest rejects a proxied blob response whose declared
// content digest does not match the requested digest. A missing header is
// allowed because the body is still verified while it is cached.
func validateProxyResponseDigest(header http.Header, expected digest.Digest) error {
	raw := strings.TrimSpace(header.Get(consts.ContentDigest))
	if raw == "" {
		return nil
	}
	got, err := digest.Parse(raw)
	if err != nil || got != expected {
		return errcode.DSErrCodeDigestInvalid
	}
	return nil
}

// cacheProxyBlob streams a proxied blob into the content-addressed store only
// after verifying its content digest and then creates the blob row.
func (s *service) cacheProxyBlob(ctx context.Context, dgest digest.Digest, digestStr string, blobSize int64, contentType string, reader io.Reader) {
	verifier := dgest.Verifier()
	uploadErr := s.Storage.Upload(ctx, utils.GenBlobPathByDigest(dgest), io.TeeReader(io.LimitReader(reader, blobSize), verifier))
	if uploadErr != nil {
		slog.Error("upload blob failed", "err", uploadErr, "digest", digestStr)
		return
	}
	if !verifier.Verified() {
		slog.Error("proxy blob digest mismatch", "digest", digestStr)
		if delErr := s.Storage.Delete(ctx, utils.GenBlobPathByDigest(dgest)); delErr != nil {
			slog.Error("delete invalid proxy blob failed", "err", delErr, "digest", digestStr)
		}
		return
	}
	capacity := int64(0)
	if s.Config != nil {
		capacity = s.Config.Storage.Capacity.Bytes()
	}
	createErr := query.Q.Transaction(func(tx *query.Query) error {
		if err := reporegistry.NewQuotaUsage(tx).ReserveGlobal(ctx, blobSize, capacity); err != nil {
			return err
		}
		return reporegistry.NewBlob(tx).Create(ctx, &models.Blob{
			ID:          ulid.NewString(),
			Digest:      digestStr,
			Size:        blobSize,
			ContentType: contentType,
			PushedAt:    time.Now().UnixMilli(),
		})
	})
	if createErr != nil {
		slog.Error("create blob failed", "err", createErr, "digest", digestStr)
		// The transaction rolled back both the row and the
		// reservation. If no other row owns this digest, remove the
		// cached object.
		if exists, err := s.RepoBlob.Exists(ctx, digestStr); err == nil && !exists {
			if delErr := s.Storage.Delete(ctx, utils.GenBlobPathByDigest(dgest)); delErr != nil {
				slog.Error("delete orphan proxy blob failed", "err", delErr, "digest", digestStr)
			}
		}
	}
}

// proxyReadCloser wraps a TeeReader, the upstream body and the pipe feeding the
// cache upload goroutine. Closing it before the full blob was streamed aborts
// the upload so the goroutine exits and no partial blob is cached.
type proxyReadCloser struct {
	io.Reader
	body       io.ReadCloser
	pipeWriter *io.PipeWriter
	cancel     context.CancelFunc
	size       int64
	read       int64
	eof        bool
}

func (p *proxyReadCloser) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	p.read += int64(n)
	if errors.Is(err, io.EOF) {
		p.eof = true
	}
	return n, err
}

func (p *proxyReadCloser) Close() error {
	if p.pipeWriter != nil {
		if p.eof && p.read == p.size {
			_ = p.pipeWriter.Close()
		} else {
			if p.cancel != nil {
				p.cancel()
			}
			_ = p.pipeWriter.CloseWithError(context.Canceled)
		}
	}
	return p.body.Close()
}
