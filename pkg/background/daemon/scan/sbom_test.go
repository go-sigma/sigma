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

package scan

import (
	"testing"

	"github.com/spdx/tools-golang/spdx"
	"github.com/stretchr/testify/require"

	"github.com/go-sigma/sigma/pkg/dal/models"
)

func TestSbomSummaryFromSpdx(t *testing.T) {
	doc := &spdx.Document{
		Packages: []*spdx.Package{
			{
				PackageName: "busybox",
				PackageExternalReferences: []*spdx.PackageExternalReference{
					{
						RefType: spdx.PackageManagerPURL,
						Locator: "pkg:apk/alpine/busybox@1.30.1-r5?arch=x86_64&distro=alpine-3.10.9",
					},
				},
			},
			{
				PackageName: "opensuse-image",
				PackageExternalReferences: []*spdx.PackageExternalReference{
					{
						RefType: spdx.PackageManagerPURL,
						Locator: "pkg:oci/opensuse-image@sha256%3Aabc?arch=arm64&tag=latest",
					},
				},
			},
		},
	}

	artifact := &models.Artifact{ConfigRaw: []byte(`{"os":"linux","architecture":"amd64"}`)}
	require.Equal(t, reportSbom{
		Distro:       reportDistro{Name: "alpine", Version: "3.10.9"},
		Os:           "linux",
		Architecture: "amd64",
	}, sbomSummaryFromSpdx(doc, artifact))

	// Without a readable artifact config the architecture comes from the root OCI purl.
	report := sbomSummaryFromSpdx(doc, &models.Artifact{})
	require.Equal(t, reportDistro{Name: "alpine", Version: "3.10.9"}, report.Distro)
	require.Empty(t, report.Os)
	require.Equal(t, "arm64", report.Architecture)
}

func TestSbomRawPath(t *testing.T) {
	require.Equal(t, "sigma/sboms/artifact-id.spdx.json.gz", sbomRawPath("artifact-id"))
}

func TestSplitDistroQualifier(t *testing.T) {
	require.Equal(t, reportDistro{}, splitDistroQualifier(""))
	require.Equal(t, reportDistro{Name: "wolfi"}, splitDistroQualifier("wolfi"))
	require.Equal(t, reportDistro{Name: "debian", Version: "12"}, splitDistroQualifier("debian-12"))
	require.Equal(t, reportDistro{Name: "opensuse-leap", Version: "15.4"}, splitDistroQualifier("opensuse-leap-15.4"))
}
