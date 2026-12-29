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

package utils

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-sigma/sigma/pkg/consts"
)

const replicationSignatureSkew = 5 * time.Minute

func replicationSignature(secret, method, requestPath, origin, timestamp string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strings.ToUpper(method) + "\n" + requestPath + "\n" + origin + "\n" + timestamp))
	return mac.Sum(nil)
}

// SetReplicationHeaders signs the replication origin and sets the origin, timestamp and
// signature headers on header. It leaves header untouched when the secret or origin is empty.
func SetReplicationHeaders(header http.Header, secret, method, requestPath, origin string, now time.Time) {
	if secret == "" || origin == "" || header == nil {
		return
	}
	timestamp := strconv.FormatInt(now.Unix(), 10)
	header.Set(consts.HeaderReplicationOrigin, origin)
	header.Set(consts.HeaderReplicationTimestamp, timestamp)
	header.Set(consts.HeaderReplicationSignature, hex.EncodeToString(replicationSignature(secret, method, requestPath, origin, timestamp)))
}

// VerifiedReplicationOrigin returns the replication origin carried by header only when its
// HMAC signature and timestamp are valid for the given request. Otherwise it returns "".
func VerifiedReplicationOrigin(secret, method, requestPath string, header http.Header, now time.Time) string {
	if secret == "" || header == nil {
		return ""
	}
	origin := strings.TrimSpace(header.Get(consts.HeaderReplicationOrigin))
	timestamp := strings.TrimSpace(header.Get(consts.HeaderReplicationTimestamp))
	signature := strings.TrimSpace(header.Get(consts.HeaderReplicationSignature))
	if origin == "" || timestamp == "" || signature == "" {
		return ""
	}
	unix, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ""
	}
	requestTime := time.Unix(unix, 0)
	if now.Sub(requestTime) > replicationSignatureSkew || requestTime.Sub(now) > replicationSignatureSkew {
		return ""
	}
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size {
		return ""
	}
	if !hmac.Equal(provided, replicationSignature(secret, method, requestPath, origin, timestamp)) {
		return ""
	}
	return origin
}

// WithVerifiedReplicationOrigin adds the verified replication origin from req to ctx.
// Unsigned, invalid or stale origin headers are ignored.
func WithVerifiedReplicationOrigin(ctx context.Context, secret string, req *http.Request, now time.Time) context.Context {
	if req == nil {
		return ctx
	}
	origin := VerifiedReplicationOrigin(secret, req.Method, req.URL.Path, req.Header, now)
	if origin == "" {
		return ctx
	}
	return WithReplicationOrigin(ctx, origin)
}
