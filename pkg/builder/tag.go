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

package builder

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/utils"
)

const workspace = "/code"

// cacheTag is the tag buildkit pushes its registry cache manifest to and imports it from on the
// next build of the same repository.
const cacheTag = "buildcache"

// genTag 生成完整的镜像名称（含 tag）
func (f *BuildFlow) genTag() (string, error) {
	var tagOption = api.BuildTagOption{}
	if f.Source != enums.BuilderSourceDockerfile {
		r, err := git.PlainOpen(workspace)
		if err != nil {
			return "", err
		}
		tagRefs, err := r.Tags()
		if err != nil {
			return "", err
		}
		var latestTag = struct {
			ref  *plumbing.Reference
			when time.Time
		}{}
		err = tagRefs.ForEach(func(tagRef *plumbing.Reference) error {
			commitObj, err := r.CommitObject(tagRef.Hash())
			if err != nil {
				return err
			}
			if latestTag.ref == nil || commitObj.Committer.When.After(latestTag.when) {
				latestTag.ref = tagRef
				latestTag.when = commitObj.Committer.When
			}
			return nil
		})
		if err != nil {
			return "", err
		}

		ref, err := r.Head()
		if err != nil {
			return "", err
		}

		branchName := ref.Name().Short()

		tagOption = api.BuildTagOption{
			ScmBranch: branchName,
			ScmRef:    ref.Hash().String(),
		}
		if latestTag.ref != nil {
			tagOption.ScmTag = strings.TrimPrefix(latestTag.ref.String(), "refs/tags/")
		}
	}

	tagBytes, err := base64.StdEncoding.DecodeString(f.Tag)
	if err != nil {
		return "", err
	}
	tag, err := utils.RenderTagTemplate(string(tagBytes), tagOption)
	if err != nil {
		return "", err
	}
	repositoryBytes, err := base64.StdEncoding.DecodeString(f.Repository)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s:%s", utils.TrimHTTP(f.Endpoint), string(repositoryBytes), tag), nil
}

// cacheRef 返回该仓库 buildkit registry cache 的引用（registry/repository:buildcache）。
// The cache lives next to the image tag, so the builder only needs the push permission it
// already has for the repository.
func (f *BuildFlow) cacheRef() (string, error) {
	repositoryBytes, err := base64.StdEncoding.DecodeString(f.Repository)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s:%s", utils.TrimHTTP(f.Endpoint), string(repositoryBytes), cacheTag), nil
}
