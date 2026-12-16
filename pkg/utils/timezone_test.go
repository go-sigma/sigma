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
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseTimezone(t *testing.T) {
	loc, err := ParseTimezone("")
	require.NoError(t, err)
	require.Same(t, time.UTC, loc)

	loc, err = ParseTimezone("Asia/Shanghai")
	require.NoError(t, err)
	require.Equal(t, "Asia/Shanghai", loc.String())

	_, err = ParseTimezone("Not/A_Timezone")
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid timezone")
}

func TestTimezoneOrDefault(t *testing.T) {
	require.Same(t, time.UTC, TimezoneOrDefault(nil))

	loc := time.FixedZone("test", 8*60*60)
	require.Same(t, loc, TimezoneOrDefault(loc))
}
