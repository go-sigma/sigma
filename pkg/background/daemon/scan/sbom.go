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

package scan

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strings"

	spdxjson "github.com/spdx/tools-golang/json"
	"github.com/spdx/tools-golang/spdx"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/storage"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

// reportDistro is the OS distribution identity extracted from a syft report.
type reportDistro struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// reportSbom mirrors the summary fields (distro, OS, architecture) that sigma persists from a syft SPDX document.
type reportSbom struct {
	Distro       reportDistro `json:"distro"`
	Os           string       `json:"os"`
	Architecture string       `json:"architecture"`
}

// imageConfigSummary is the subset of the OCI image config that carries the platform identity.
type imageConfigSummary struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
}

// sbomSummaryFromSpdx extracts the summary sigma persists from a syft SPDX JSON document.
// The distro qualifier lives on the package purls, while the image platform comes from the
// artifact config, falling back to the root OCI package purl for the architecture.
func sbomSummaryFromSpdx(doc *spdx.Document, artifact *models.Artifact) reportSbom {
	var report reportSbom
	if artifact != nil && len(artifact.ConfigRaw) > 0 {
		var config imageConfigSummary
		if err := json.Unmarshal(artifact.ConfigRaw, &config); err != nil {
			slog.Warn("decode artifact config for sbom summary failed", "err", err, "artifact_id", artifact.ID)
		} else {
			report.Os = config.OS
			report.Architecture = config.Architecture
		}
	}

	var rootArchitecture string
	if doc != nil {
		for _, pkg := range doc.Packages {
			if pkg == nil {
				continue
			}
			for _, ref := range pkg.PackageExternalReferences {
				if ref == nil || ref.RefType != spdx.PackageManagerPURL {
					continue
				}
				qualifiers := purlQualifiers(ref.Locator)
				if report.Distro.Name == "" {
					if distro := qualifiers.Get("distro"); distro != "" {
						report.Distro = splitDistroQualifier(distro)
					}
				}
				if rootArchitecture == "" && strings.HasPrefix(ref.Locator, "pkg:oci/") {
					rootArchitecture = qualifiers.Get("arch")
				}
			}
		}
	}
	if report.Architecture == "" {
		report.Architecture = rootArchitecture
	}
	return report
}

// purlQualifiers parses the query qualifiers of a package URL.
func purlQualifiers(locator string) url.Values {
	_, rawQuery, ok := strings.Cut(locator, "?")
	if !ok {
		return nil
	}
	rawQuery, _, _ = strings.Cut(rawQuery, "#")
	qualifiers, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil
	}
	return qualifiers
}

// splitDistroQualifier splits the purl "distro" qualifier back into name and version.
// The separator is the last hyphen so distro IDs that contain a hyphen stay intact.
func splitDistroQualifier(value string) reportDistro {
	if value == "" {
		return reportDistro{}
	}
	if idx := strings.LastIndex(value, "-"); idx > 0 {
		return reportDistro{Name: value[:idx], Version: value[idx+1:]}
	}
	return reportDistro{Name: value}
}

func runnerSbom(ctx context.Context, p params, artifact *models.Artifact, statusChan chan decoratorArtifactStatus) error {
	defer close(statusChan)
	statusChan <- decoratorArtifactStatus{Daemon: enums.DaemonSbom, Status: enums.TaskCommonStatusDoing, Message: ""}

	repoUser := p.UserRepository
	userObj, err := repoUser.GetByUsername(ctx, consts.UserInternal)
	if err != nil {
		return err
	}
	authorization, err := p.TokenSvc.New(string(userObj.ID), p.Config.Auth.Jwt.Ttl)
	if err != nil {
		return err
	}

	image := fmt.Sprintf("%s/%s@%s", utils.TrimHTTP(p.Config.HTTP.InternalEndpoint), artifact.Repository.Name, artifact.Digest)
	filename := fmt.Sprintf("%s.spdx.json", ulid.NewString())

	cmd := exec.Command("syft", "scan", "-q", "-o", fmt.Sprintf("spdx-json=%s", filename), fmt.Sprintf("registry:%s", image)) // nolint: gosec
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = append(cmd.Env, fmt.Sprintf("SYFT_REGISTRY_AUTH_TOKEN=%s", authorization))
	if strings.HasPrefix(p.Config.HTTP.InternalEndpoint, "http://") {
		cmd.Env = append(cmd.Env, "SYFT_REGISTRY_INSECURE_USE_HTTP=true")
	}
	if strings.HasPrefix(p.Config.HTTP.InternalEndpoint, "https://") {
		cmd.Env = append(cmd.Env, "SYFT_REGISTRY_INSECURE_SKIP_TLS_VERIFY=true")
	}

	slog.Info("start sbom artifact", "artifactDigest", artifact.Digest, "env", utils.RedactEnv(cmd.Env), "cmd", cmd.String())

	defer func() {
		if utils.IsFile(filename) {
			e := os.Remove(filename)
			if e != nil {
				slog.Warn("remove file failed", "err", e)
			}
		}
	}()

	err = cmd.Run()
	if err != nil {
		var stdoutBytes = stdout.Bytes()
		var stderrBytes = stderr.Bytes()
		slog.Error("run syft failed", "err", err, "stdout", string(stdoutBytes), "stderr", string(stderrBytes))
		statusChan <- decoratorArtifactStatus{
			Daemon:  enums.DaemonSbom,
			Status:  enums.TaskCommonStatusFailed,
			Stdout:  stdoutBytes,
			Stderr:  stderrBytes,
			Message: fmt.Sprintf("Run syft failed: %s", err.Error()),
		}
		return err
	}

	fileContent, err := os.Open(filename)
	if err != nil {
		slog.Error("open sbom file failed", "err", err, "filename", filename)
		statusChan <- decoratorArtifactStatus{
			Daemon:  enums.DaemonSbom,
			Status:  enums.TaskCommonStatusFailed,
			Stdout:  []byte(""),
			Stderr:  []byte(""),
			Message: fmt.Sprintf("Open sbom file(%s) failed: %v", filename, err),
		}
		return err
	}
	defer func() {
		fileContent.Close() // nolint: errcheck
	}()
	spdxObj, err := spdxjson.Read(fileContent)
	if err != nil {
		slog.Error("decode sbom file failed", "err", err, "filename", filename)
		statusChan <- decoratorArtifactStatus{
			Daemon:  enums.DaemonSbom,
			Status:  enums.TaskCommonStatusFailed,
			Stdout:  []byte(""),
			Stderr:  []byte(""),
			Message: fmt.Sprintf("Decode sbom file(%s) failed: %v", filename, err),
		}
		return err
	}
	report := sbomSummaryFromSpdx(spdxObj, artifact)
	reportBytes, err := json.Marshal(report)
	if err != nil {
		slog.Error("marshal report failed", "err", err)
		statusChan <- decoratorArtifactStatus{Daemon: enums.DaemonSbom, Status: enums.TaskCommonStatusFailed, Message: err.Error()}
		return err
	}

	rawPath := sbomRawPath(string(artifact.ID))
	if err = storage.UploadGzipFile(ctx, p.StorageDriver, filename, rawPath); err != nil {
		slog.Error("upload compressed sbom failed", "err", err, "path", rawPath)
		statusChan <- decoratorArtifactStatus{Daemon: enums.DaemonSbom, Status: enums.TaskCommonStatusFailed, Message: err.Error()}
		return err
	}

	slog.Info("success sbom artifact", "artifactDigest", artifact.Digest, "path", rawPath)

	statusChan <- decoratorArtifactStatus{Daemon: enums.DaemonSbom,
		Status:  enums.TaskCommonStatusSuccess,
		Message: "", RawPath: rawPath, Result: reportBytes}

	return nil
}

func sbomRawPath(artifactID string) string {
	return path.Join(consts.Sboms, artifactID+".spdx.json.gz")
}
