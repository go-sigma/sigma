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

package repositories

import (
	"strings"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/dal/models"
	"github.com/go-sigma/sigma/pkg/utils/ulid"
)

// newBuilderItem builds the API representation of a builder. Secret SCM
// credentials (token, password, SSH key) are intentionally never returned.
func newBuilderItem(builderObj *models.Builder, scmProvider *enums.ScmProvider) *api.BuilderItem {
	platforms := []enums.OciPlatform{}
	for p := range strings.SplitSeq(builderObj.BuildkitPlatforms, ",") {
		platforms = append(platforms, enums.OciPlatform(p))
	}
	return &api.BuilderItem{
		ID:           string(builderObj.ID),
		RepositoryID: string(builderObj.RepositoryID),

		Source: builderObj.Source,

		CodeRepositoryID: ulid.StringPtr(builderObj.CodeRepositoryID),

		Dockerfile: new(string(builderObj.Dockerfile)),

		ScmRepository:     builderObj.ScmRepository,
		ScmCredentialType: builderObj.ScmCredentialType,
		ScmUsername:       builderObj.ScmUsername,
		ScmProvider:       scmProvider,

		ScmBranch: builderObj.ScmBranch,

		ScmDepth:     builderObj.ScmDepth,
		ScmSubmodule: builderObj.ScmSubmodule,

		CronRule:        builderObj.CronRule,
		CronBranch:      builderObj.CronBranch,
		CronTagTemplate: builderObj.CronTagTemplate,

		WebhookBranchName:        builderObj.WebhookBranchName,
		WebhookBranchTagTemplate: builderObj.WebhookBranchTagTemplate,
		WebhookTagTagTemplate:    builderObj.WebhookTagTagTemplate,

		BuildkitInsecureRegistries: strings.Split(builderObj.BuildkitInsecureRegistries, ","),
		BuildkitContext:            builderObj.BuildkitContext,
		BuildkitDockerfile:         builderObj.BuildkitDockerfile,
		BuildkitPlatforms:          platforms,
		BuildkitBuildArgs:          builderObj.BuildkitBuildArgs,
	}
}
