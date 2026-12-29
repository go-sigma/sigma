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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/api"
)

func TestRenderTagTemplate(t *testing.T) {
	tag, err := RenderTagTemplate("nightly-{{ .ScmBranch }}-{{ now | date \"20060102\" }}", api.BuildTagOption{ScmBranch: "main"})
	require.NoError(t, err)
	require.Regexp(t, `^nightly-main-\d{8}$`, tag)

	tag, err = RenderTagTemplate("{{ .ScmBranch | upper }}-{{ printf \"%s\" .ScmTag }}", api.BuildTagOption{ScmBranch: "main", ScmTag: "v0.1"})
	require.NoError(t, err)
	require.Equal(t, "MAIN-v0.1", tag)

	_, err = RenderTagTemplate("{{ .ScmBranch", api.BuildTagOption{})
	require.Error(t, err)
}

func TestRenderTagTemplateRejectsUnsafeFunctions(t *testing.T) {
	const envValue = "sigma-test-marker-value"
	t.Setenv("SIGMA_TEST_TEMPLATE_MARKER", envValue)

	for _, tmpl := range []string{
		`{{ env "SIGMA_TEST_TEMPLATE_MARKER" }}/`,
		`{{ expandenv "$SIGMA_TEST_TEMPLATE_MARKER" }}/`,
		`{{ getHostByName "example.com" }}/`,
		`{{ repeat 1000000 "a" }}/`,
		`{{ indent 1000000 "a" }}/`,
		`{{ randAlphaNum 128 }}/`,
	} {
		result, err := RenderTagTemplate(tmpl, api.BuildTagOption{ScmBranch: "main"})
		require.Error(t, err, tmpl)
		require.NotContains(t, result, envValue, tmpl)
		require.NotContains(t, err.Error(), envValue, tmpl)
	}
}

func TestRenderTagTemplateBoundsOutput(t *testing.T) {
	_, err := RenderTagTemplate(strings.Repeat("a", maxTagTemplateLength+1), api.BuildTagOption{})
	require.Error(t, err)

	_, err = RenderTagTemplate(`{{ printf "%999999999s" "" }}`, api.BuildTagOption{})
	require.Error(t, err)

	_, err = RenderTagTemplate(`{{ printf "%*s" 999999999 "" }}`, api.BuildTagOption{})
	require.Error(t, err)
}
