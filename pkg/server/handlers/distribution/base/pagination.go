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

package distribution

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/go-sigma/sigma/pkg/server/errcode"
)

const maxDSPageSize = 100

// parseDSPagination parses the OCI distribution pagination query parameters.
// It returns the effective page size, the opaque last cursor, and whether the
// parameters are valid. When valid is false an error response has been written.
func parseDSPagination(c *gin.Context) (int, string, bool) {
	n := maxDSPageSize
	if nStr := c.Query("n"); nStr != "" {
		var err error
		n, err = strconv.Atoi(nStr)
		if err != nil || n < 0 {
			errcode.NewDSError(c, errcode.DSErrCodePaginationNumberInvalid)
			return 0, "", false
		}
	}
	if n > maxDSPageSize {
		n = maxDSPageSize
	}
	return n, c.Query("last"), true
}

// setNextLink writes a Link header pointing at the next page. Callers must only
// invoke it when at least one more result exists.
func setNextLink(c *gin.Context, location string, n int, last string) {
	values := url.Values{}
	values.Set("n", strconv.Itoa(n))
	values.Set("last", last)
	c.Writer.Header().Set("Link", fmt.Sprintf("<%s?%s>; rel=\"next\"", location, values.Encode()))
}
