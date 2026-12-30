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
	"fmt"
	"strings"

	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
)

// checker validates the build parameters.
func (f *BuildFlow) checker() error {
	if f.Authorization == "" {
		return fmt.Errorf("AUTHORIZATION should be set")
	}

	if f.Source != enums.BuilderSourceDockerfile && (f.ScmCredentialType == nil || !f.ScmCredentialType.IsValid()) {
		return fmt.Errorf("SCM_CREDENTIAL_TYPE should be one of 'ssh', 'token' or 'none', but got '%s'", f.ScmCredentialType.String())
	}

	if f.ScmCredentialType != nil && ptr.To(f.ScmCredentialType) == enums.ScmCredentialTypeSsh && ptr.To(f.ScmSshKey) == "" {
		return fmt.Errorf("SCM_SSH_KEY should be set, if SCM_CREDENTIAL_TYPE is 'ssh'")
	}

	if f.ScmCredentialType != nil && ptr.To(f.ScmCredentialType) == enums.ScmCredentialTypeToken && ptr.To(f.ScmToken) == "" {
		return fmt.Errorf("env SCM_TOKEN should be set, if SCM_CREDENTIAL_TYPE is 'token'")
	}

	if f.ScmCredentialType != nil && ptr.To(f.ScmCredentialType) == enums.ScmCredentialTypeToken &&
		(!strings.HasPrefix(ptr.To(f.ScmRepository), "http://") && !strings.HasPrefix(ptr.To(f.ScmRepository), "https://")) {
		return fmt.Errorf("env SCM_REPOSITORY should be started with 'http://' or 'https://', if SCM_CREDENTIAL_TYPE is 'token'")
	}
	if f.ScmCredentialType != nil && ptr.To(f.ScmCredentialType) == enums.ScmCredentialTypeUsername && (ptr.To(f.ScmUsername) == "" || ptr.To(f.ScmPassword) == "") {
		return fmt.Errorf("env SCM_USERNAME and SCM_PASSWORD should be set, if SCM_CREDENTIAL_TYPE is 'username'")
	}

	if f.Source != enums.BuilderSourceDockerfile && (f.ScmProvider == nil || !f.ScmProvider.IsValid()) {
		return fmt.Errorf("env SCM_PROVIDER should be one of 'github', 'gitlab' or 'bitbucket', but got '%s'", f.ScmProvider.String())
	}
	for _, platform := range f.BuildkitPlatforms {
		if !platform.IsValid() {
			return fmt.Errorf("env BUILDKIT_PLATFORMS is invalid")
		}
	}

	if len(f.OciRegistryDomain) != len(f.OciRegistryUsername) || len(f.OciRegistryDomain) != len(f.OciRegistryPassword) {
		return fmt.Errorf("env OCI_REGISTRY_DOMAIN length should equal OCI_REGISTRY_USERNAME and OCI_REGISTRY_PASSWORD")
	}

	if f.SigningPrivateKey == "" {
		return fmt.Errorf("SIGNING_PRIVATE_KEY should be set")
	}

	return nil
}
