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

package clients

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"path"

	"github.com/distribution/distribution/v3"

	"github.com/go-sigma/sigma/pkg/consts"
)

// GetManifest fetches the manifest at GET /v2/<repository>/manifests/<reference>, advertising the Docker v2 and OCI manifest/index media types, and unmarshals the body according to the response Content-Type. It errors on transport failure, any status other than 200 OK, a body read failure, or an unsupported media type.
func (c *clients) GetManifest(ctx context.Context, repository, reference string) (distribution.Manifest, distribution.Descriptor, error) {
	var header = http.Header{}
	header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.v2+json")
	header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.list.v2+json")
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.index.v1+json")
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.manifest.v1+json")
	statusCode, header, reader, err := c.DoRequest(ctx, http.MethodGet, path.Join("/v2/", repository, "manifests", reference), nil)
	if err != nil {
		return nil, distribution.Descriptor{}, err
	}
	if statusCode != 200 {
		return nil, distribution.Descriptor{}, fmt.Errorf("response status code: %d", statusCode)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, distribution.Descriptor{}, fmt.Errorf("get manifest body failed: %v", err)
	}
	contentType := header.Get(consts.HeaderContentType)
	manifest, descriptor, err := distribution.UnmarshalManifest(contentType, data)
	if err != nil {
		return nil, distribution.Descriptor{}, err
	}
	return manifest, descriptor, nil
}

// GetManifestRaw fetches the raw manifest bytes and content type for reference.
func (c *clients) GetManifestRaw(ctx context.Context, repository, reference string) ([]byte, string, error) {
	var header = http.Header{}
	header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.v2+json")
	header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.list.v2+json")
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.index.v1+json")
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.manifest.v1+json")
	statusCode, respHeader, reader, err := c.DoRequest(ctx, http.MethodGet, path.Join("/v2/", repository, "manifests", reference), header)
	if err != nil {
		return nil, "", err
	}
	if statusCode != http.StatusOK {
		return nil, "", fmt.Errorf("response status code: %d", statusCode)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, "", fmt.Errorf("get manifest body failed: %v", err)
	}
	return data, respHeader.Get(consts.HeaderContentType), nil
}

// PutManifest pushes a manifest by reference.
func (c *clients) PutManifest(ctx context.Context, repository, reference, mediaType string, raw []byte, headers http.Header) error {
	if headers == nil {
		headers = http.Header{}
	}
	headers.Set(consts.HeaderContentType, mediaType)
	statusCode, _, _, err := c.DoRequest(ctx, http.MethodPut, path.Join("/v2/", repository, "manifests", reference), headers, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if statusCode != http.StatusCreated && statusCode != http.StatusOK {
		return fmt.Errorf("response status code: %d", statusCode)
	}
	return nil
}

// DeleteManifest deletes a tag or digest by reference.
func (c *clients) DeleteManifest(ctx context.Context, repository, reference string, headers http.Header) error {
	if headers == nil {
		headers = http.Header{}
	}
	statusCode, _, _, err := c.DoRequest(ctx, http.MethodDelete, path.Join("/v2/", repository, "manifests", reference), headers)
	if err != nil {
		return err
	}
	if statusCode == http.StatusNotFound {
		return nil
	}
	if statusCode != http.StatusAccepted && statusCode != http.StatusOK && statusCode != http.StatusNoContent {
		return fmt.Errorf("response status code: %d", statusCode)
	}
	return nil
}

// HeadManifest reports whether a manifest exists via HEAD /v2/<repository>/manifests/<reference>. A 404 returns (false, nil), 200 returns (true, nil), and any other status is an error.
func (c *clients) HeadManifest(ctx context.Context, repository, reference string) (bool, error) {
	var header = http.Header{}
	header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.v2+json")
	header.Add(consts.HeaderAccept, "application/vnd.docker.distribution.manifest.list.v2+json")
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.index.v1+json")
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.manifest.v1+json")
	statusCode, _, _, err := c.DoRequest(ctx, http.MethodHead, path.Join("/v2/", repository, "manifests", reference), nil)
	if err != nil {
		return false, err
	}
	if statusCode == http.StatusNotFound {
		return false, nil
	}
	if statusCode != 200 {
		return false, fmt.Errorf("response status code: %d", statusCode)
	}
	return true, nil
}

// GetReferrers fetches the OCI referrers index for a digest. A 404 is treated as no referrers.
func (c *clients) GetReferrers(ctx context.Context, repository, digest string) ([]distribution.Descriptor, error) {
	header := http.Header{}
	header.Add(consts.HeaderAccept, "application/vnd.oci.image.index.v1+json")
	statusCode, _, reader, err := c.DoRequest(ctx, http.MethodGet, path.Join("/v2/", repository, "referrers", digest), header)
	if err != nil {
		return nil, err
	}
	if statusCode == http.StatusNotFound {
		return nil, nil
	}
	if statusCode != http.StatusOK {
		return nil, fmt.Errorf("response status code: %d", statusCode)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("get referrers body failed: %v", err)
	}
	var index struct {
		Manifests []distribution.Descriptor `json:"manifests"`
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("unmarshal referrers index failed: %w", err)
	}
	return index.Manifests, nil
}
