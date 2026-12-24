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

import "context"

type replicationOriginKey struct{}

// WithReplicationOrigin stores the replication origin host in the context.
func WithReplicationOrigin(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, replicationOriginKey{}, origin)
}

// ReplicationOrigin returns the replication origin host from the context.
func ReplicationOrigin(ctx context.Context) string {
	origin, _ := ctx.Value(replicationOriginKey{}).(string)
	return origin
}
