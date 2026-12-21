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

package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"strings"

	corev1 "k8s.io/api/core/v1"
	k8srand "k8s.io/apimachinery/pkg/util/rand"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/background/build"
	buildlogger "github.com/go-sigma/sigma/pkg/background/build/logger"
	"github.com/go-sigma/sigma/pkg/config"
	"github.com/go-sigma/sigma/pkg/consts"
	dalredis "github.com/go-sigma/sigma/pkg/dal/redis"
	repobuilder "github.com/go-sigma/sigma/pkg/dal/repository/builder"
	reposetting "github.com/go-sigma/sigma/pkg/dal/repository/setting"
	repouser "github.com/go-sigma/sigma/pkg/dal/repository/user"
	"github.com/go-sigma/sigma/pkg/service/token"
	"github.com/go-sigma/sigma/pkg/utils"
	"github.com/go-sigma/sigma/pkg/utils/crypt"
	"github.com/go-sigma/sigma/pkg/utils/ptr"
)

//go:generate go tool mockgen -destination=runtime_mocks.go -package=runtime github.com/go-sigma/sigma/pkg/background/build/runtime Builder

// Builder controls one runtime backend for executing build runners.
type Builder interface {
	// Start launches a build runner with the given build configuration.
	Start(ctx context.Context, builderConfig Config) error
	// Stop terminates the build runner identified by builderID and runnerID.
	Stop(ctx context.Context, builderID, runnerID string) error
	// Restart terminates an existing build runner and starts it again.
	Restart(ctx context.Context, builderConfig Config) error
	// LogStream streams live runner logs to writer.
	LogStream(ctx context.Context, builderID, runnerID string, writer io.Writer) error
}

// Config contains the build request and runtime-specific host settings.
type Config struct {
	api.Builder
	ExtraHosts []string
}

// Driver is the selected build runner runtime driver.
var Driver Builder

// Factory creates a build runner runtime driver.
type Factory interface {
	New(config *config.Configuration, coordinator build.Coordinator) (Builder, error)
}

// DriverFactories stores registered build runner runtime driver factories.
var DriverFactories = make(map[string]Factory)

// InitializeLogStore initializes the persistent build log store when the builder is enabled.
// API-only servers use it without starting a build runtime so finished runner logs can be read.
func InitializeLogStore(config *config.Configuration) error {
	if !config.Daemon.Builder.Enabled {
		return nil
	}
	return buildlogger.InitializeLogStore()
}

// Initialize selects and initializes the configured build runner runtime.
func Initialize(config *config.Configuration) error {
	if !config.Daemon.Builder.Enabled {
		return nil
	}
	builderType := config.Daemon.Builder.Type
	factory, ok := DriverFactories[builderType.String()]
	if !ok {
		return fmt.Errorf("builder driver %s not registered", builderType.String())
	}
	var err error
	err = InitializeLogStore(config)
	if err != nil {
		return err
	}
	coordinator := build.NewCoordinator(repobuilder.NewBuilder(), buildlogger.LogStoreDriver)
	Driver, err = factory.New(config, coordinator)
	if err != nil {
		return err
	}
	return nil
}

// BuildEnv builds the environment variables passed to a build runtime.
func BuildEnv(builderConfig Config) ([]string, error) {
	config := config.GetConfig()

	ctx := context.Background()

	repoUser := repouser.NewUser()
	userObj, err := repoUser.GetByUsername(ctx, consts.UserInternal)
	if err != nil {
		return nil, err
	}
	tokenSvc, err := token.NewWithConfig(config, dalredis.NewClientFactory(config))
	if err != nil {
		return nil, err
	}
	authorization, err := tokenSvc.New(string(userObj.ID), config.Auth.Jwt.Ttl)
	if err != nil {
		return nil, err
	}

	if after, ok := strings.CutPrefix(config.HTTP.BuilderEndpoint(), "https://"); ok {
		builderConfig.BuildkitInsecureRegistries = append(builderConfig.BuildkitInsecureRegistries, after)
	} else if after, ok := strings.CutPrefix(config.HTTP.BuilderEndpoint(), "http://"); ok {
		builderConfig.BuildkitInsecureRegistries = append(builderConfig.BuildkitInsecureRegistries, fmt.Sprintf("%s@http", after))
	}

	repoSetting := reposetting.NewSetting()
	privateKey, err := repoSetting.Get(ctx, consts.SettingSignPrivateKey)
	if err != nil {
		return nil, err
	}

	builderKey := fmt.Sprintf("%s-%s", builderConfig.BuilderID, builderConfig.RunnerID)
	// seal encrypts one secret with AES-256-GCM, so the builder process can prove
	// the value was produced by this instance and was not tampered with.
	seal := func(name, value string) (string, error) {
		sealed, err := crypt.Seal(builderKey, value)
		if err != nil {
			return "", fmt.Errorf("seal %s failed: %w", name, err)
		}
		return sealed, nil
	}

	sealedAuthorization, err := seal("authorization", authorization)
	if err != nil {
		return nil, err
	}
	sealedSigningPrivateKey, err := seal("signing private key", string(privateKey.Val))
	if err != nil {
		return nil, err
	}

	buildConfigEnvs := []string{
		fmt.Sprintf("BUILDER_ID=%s", builderConfig.BuilderID),
		fmt.Sprintf("RUNNER_ID=%s", builderConfig.RunnerID),

		fmt.Sprintf("ENDPOINT=%s", config.HTTP.BuilderEndpoint()),
		fmt.Sprintf("ENDPOINT_TLS_VERIFY=%t", config.Daemon.Builder.TLSVerifyEnabled()),
		fmt.Sprintf("AUTHORIZATION=%s", sealedAuthorization),
		fmt.Sprintf("REPOSITORY=%s", builderConfig.Repository),
		fmt.Sprintf("TAG=%s", builderConfig.Tag),

		fmt.Sprintf("SOURCE=%s", builderConfig.Source.String()),

		fmt.Sprintf("DOCKERFILE=%s", ptr.To(builderConfig.Dockerfile)),

		fmt.Sprintf("OCI_REGISTRY_DOMAIN=%s", strings.Join(builderConfig.OciRegistryDomain, ",")),
		fmt.Sprintf("OCI_REGISTRY_USERNAME=%s", strings.Join(builderConfig.OciRegistryUsername, ",")),

		fmt.Sprintf("BUILDKIT_INSECURE_REGISTRIES=%s", strings.Join(builderConfig.BuildkitInsecureRegistries, ",")),
		fmt.Sprintf("BUILDKIT_CACHE_DIR=%s", builderConfig.BuildkitCacheDir),
		fmt.Sprintf("BUILDKIT_CONTEXT=%s", builderConfig.BuildkitContext),
		fmt.Sprintf("BUILDKIT_DOCKERFILE=%s", builderConfig.BuildkitDockerfile),
		fmt.Sprintf("BUILDKIT_PLATFORMS=%s", utils.StringsJoin(builderConfig.BuildkitPlatforms, ",")),
		fmt.Sprintf("BUILDKIT_BUILD_ARGS=%s", strings.Join(builderConfig.BuildkitBuildArgs, ",")),
		fmt.Sprintf("BUILDKIT_CACHE_ENABLED=%t", builderConfig.BuildkitCacheEnabled),

		fmt.Sprintf("SIGNING_PRIVATE_KEY=%s", sealedSigningPrivateKey),
	}
	if builderConfig.Dockerfile != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("DOCKERFILE=%s", ptr.To(builderConfig.Dockerfile)))
	}
	if builderConfig.ScmCredentialType != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_CREDENTIAL_TYPE=%s", builderConfig.ScmCredentialType.String()))
	}
	if builderConfig.ScmProvider != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_PROVIDER=%s", builderConfig.ScmProvider.String()))
	}
	if builderConfig.ScmRepository != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_REPOSITORY=%s", ptr.To(builderConfig.ScmRepository)))
	}
	if builderConfig.ScmBranch != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_BRANCH=%s", ptr.To(builderConfig.ScmBranch)))
	}
	if builderConfig.ScmDepth != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_DEPTH=%d", ptr.To(builderConfig.ScmDepth)))
	}
	if builderConfig.ScmSubmodule != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_SUBMODULE=%t", ptr.To(builderConfig.ScmSubmodule)))
	}
	if builderConfig.ScmUsername != nil {
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_USERNAME=%s", ptr.To(builderConfig.ScmUsername)))
	}
	if builderConfig.ScmPassword != nil {
		var sealedPassword string
		sealedPassword, err = seal("scm password", ptr.To(builderConfig.ScmPassword))
		if err != nil {
			return nil, err
		}
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_PASSWORD=%s", sealedPassword))
	}
	if builderConfig.ScmSshKey != nil {
		var sealedSshKey string
		sealedSshKey, err = seal("scm ssh key", ptr.To(builderConfig.ScmSshKey))
		if err != nil {
			return nil, err
		}
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_SSH_KEY=%s", sealedSshKey))
	}
	if builderConfig.ScmToken != nil {
		var sealedToken string
		sealedToken, err = seal("scm token", ptr.To(builderConfig.ScmToken))
		if err != nil {
			return nil, err
		}
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("SCM_TOKEN=%s", sealedToken))
	}
	if len(builderConfig.OciRegistryPassword) != 0 {
		sealedPasswords := make([]string, 0, len(builderConfig.OciRegistryPassword))
		for _, password := range builderConfig.OciRegistryPassword {
			var sealedPassword string
			sealedPassword, err = seal("oci registry password", password)
			if err != nil {
				return nil, err
			}
			sealedPasswords = append(sealedPasswords, sealedPassword)
		}
		buildConfigEnvs = append(buildConfigEnvs, fmt.Sprintf("OCI_REGISTRY_PASSWORD=%s", strings.Join(sealedPasswords, ",")))
	}
	if len(builderConfig.ExtraHosts) > 0 {
		buildConfigEnvs = append(buildConfigEnvs,
			fmt.Sprintf("EXTRA_HOSTS=%s", strings.Join(builderConfig.ExtraHosts, ",")))
	}

	return buildConfigEnvs, nil
}

// BuildK8sEnv converts build runner environment variables to Kubernetes values.
func BuildK8sEnv(builderConfig Config) ([]corev1.EnvVar, error) {
	envs, err := BuildEnv(builderConfig)
	if err != nil {
		return nil, err
	}
	var k8sEnvs = make([]corev1.EnvVar, 0, len(envs))
	for _, env := range envs {
		s := strings.SplitN(env, "=", 2)
		k8sEnvs = append(k8sEnvs, corev1.EnvVar{
			Name:  s[0],
			Value: s[1],
		})
	}
	return k8sEnvs, nil
}

// BuildEnvMap converts build runner environment variables to a name-value map.
func BuildEnvMap(builderConfig Config) (map[string]string, error) {
	envs, err := BuildEnv(builderConfig)
	if err != nil {
		return nil, err
	}
	var res = make(map[string]string, len(envs))
	for _, env := range envs {
		s := strings.SplitN(env, "=", 2)
		res[s[0]] = s[1]
	}
	return res, nil
}

const (
	// ContainerPrefix is the name prefix used for build runner containers.
	ContainerPrefix = "sigma-builder-"
	// ContainerNameSuffixLength is the random suffix length appended to builder container names.
	ContainerNameSuffixLength = 5

	// LabelManagedBy identifies containers and pods managed by sigma.
	LabelManagedBy = "oci-image-builder"
	// LabelBuilderID identifies the builder that owns the runtime container.
	LabelBuilderID = "builder-id"
	// LabelRunnerID identifies the runner that owns the runtime container.
	LabelRunnerID = "runner-id"
)

// BuilderCommand returns the command that starts the one-shot builder inside the builder image.
// The builder image ships the sigma binary (and its builder subcommand) only, so this is how the
// runtime containers enter the build flow.
func BuilderCommand() []string {
	return []string{"sigma", "builder"}
}

// BuilderLabels returns the labels identifying a builder runtime container or pod.
func BuilderLabels(builderID, runnerID string) map[string]string {
	return map[string]string{
		LabelManagedBy: consts.AppName,
		LabelBuilderID: builderID,
		LabelRunnerID:  runnerID,
	}
}

// BuilderLabelsFrom extracts the builder and runner IDs from container or pod labels.
func BuilderLabelsFrom(labels map[string]string) (string, string, bool) {
	if labels[LabelManagedBy] != consts.AppName {
		return "", "", false
	}
	builderID := labels[LabelBuilderID]
	runnerID := labels[LabelRunnerID]
	if builderID == "" || runnerID == "" {
		return "", "", false
	}
	return builderID, runnerID, true
}

// GenContainerName generates a short name for a runtime container or pod using the hash of the
// creation config and a random suffix, similar to Kubernetes Deployment pod names.
func GenContainerName(createConfig any) (string, error) {
	payload, err := json.Marshal(createConfig)
	if err != nil {
		return "", fmt.Errorf("marshal container create config failed: %v", err)
	}
	hasher := fnv.New32a()
	if _, err := hasher.Write(payload); err != nil {
		return "", fmt.Errorf("hash container create config failed: %v", err)
	}
	hash := k8srand.SafeEncodeString(fmt.Sprintf("%010d", hasher.Sum32()))
	return fmt.Sprintf("%s%s-%s", ContainerPrefix, hash, k8srand.String(ContainerNameSuffixLength)), nil
}
