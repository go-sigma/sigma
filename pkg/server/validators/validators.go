// Copyright 2024 sigma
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

package validators

import (
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"

	"github.com/distribution/reference"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/opencontainers/go-digest"
	"github.com/robfig/cron/v3"
	pwdvalidate "github.com/wagslane/go-password-validator"

	"github.com/go-sigma/sigma/pkg/api"
	"github.com/go-sigma/sigma/pkg/api/enums"
	"github.com/go-sigma/sigma/pkg/consts"
	"github.com/go-sigma/sigma/pkg/utils"
)

const (
	maxNamespace  = 20
	maxAvatarSize = 2 * 1024 * 1024
)

var (
	namespaceRegex              = regexp.MustCompile(`^[a-z][0-9a-z-]{0,20}$`)
	buildkitBuildArgKeyRegex    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	tagTemplateValidationSample = api.BuildTagOption{
		ScmBranch: "main",
		ScmTag:    "v0.1",
		ScmRef:    "581758eb7d96ae4d113649668fa96acc74d46e7f",
	}
)

// CustomValidator implements gin's binding.StructValidator interface.
type CustomValidator struct {
	validator *validator.Validate
}

// ValidateStruct validates the input struct. Required by binding.StructValidator.
func (cv *CustomValidator) ValidateStruct(i any) error {
	return cv.validator.Struct(i)
}

// Engine returns the underlying validator engine. Required by binding.StructValidator.
func (cv *CustomValidator) Engine() any {
	return cv.validator
}

// Initialize initializes the validator by registering it as gin's binding.Validator.
func Initialize() error {
	v, err := newValidator()
	if err != nil {
		return err
	}
	binding.Validator = &CustomValidator{validator: v}
	return nil
}

// newValidator new validator
func newValidator() (*validator.Validate, error) {
	v := validator.New()
	for _, item := range []struct {
		tag      string
		validate validator.Func
	}{
		{"is_valid_namespace_role", ValidateRetentionPattern},
		{"is_valid_retention_pattern", ValidateRetentionPattern},
		{"is_valid_retention_rule_type", ValidateRetentionRuleType},
		{"is_valid_cron_rule", ValidateCronRule},
		{"is_valid_user_role", ValidateUserRole},
		{"is_valid_user_status", ValidateUserStatue},
		{"is_valid_email", ValidateEmail},
		{"is_valid_username", ValidateUsername},
		{"is_valid_password", ValidatePassword},
		{"is_valid_namespace", ValidateNamespace},
		{"is_valid_repository", ValidateRepository},
		{"is_valid_digest", ValidateDigest},
		{"is_valid_tag", ValidateTag},
		{"is_valid_tag_template", ValidateTagTemplate},
		{"is_valid_buildkit_build_args", ValidateBuildkitBuildArgs},
		{"is_valid_visibility", ValidateVisibility},
		{"is_valid_replication_trigger_mode", ValidateReplicationTriggerMode},
		{"is_valid_provider", ValidateProvider},
		{"is_valid_scm_credential_type", ValidateScmCredentialType},
		{"is_valid_oci_platforms", ValidateOciPlatforms},
		{"is_valid_avatar", ValidateAvatar},
	} {
		if err := v.RegisterValidation(item.tag, item.validate); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// ValidateNamespaceRole reports whether the field parses as an enums.NamespaceRole;
// note the is_valid_namespace_role tag is currently bound to ValidateRetentionPattern.
func ValidateNamespaceRole(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseNamespaceRole(v)
	return err == nil
}

// ValidateRetentionPattern implements the is_valid_retention_pattern tag: the field
// is a comma-separated list of non-empty regular expressions that must all compile.
func ValidateRetentionPattern(field validator.FieldLevel) bool {
	patterns := strings.SplitSeq(field.Field().String(), ",")
	for pattern := range patterns {
		if pattern == "" {
			return false
		}
		_, err := regexp.Compile(pattern)
		if err != nil {
			return false
		}
	}
	return true
}

// ValidateRetentionRuleType implements the is_valid_retention_rule_type tag,
// accepting field values recognized by enums.ParseRetentionRuleType.
func ValidateRetentionRuleType(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseRetentionRuleType(v)
	return err == nil
}

// ValidateCronRule implements the is_valid_cron_rule tag, accepting field values
// that cron.ParseStandard parses as standard 5-field cron expressions.
func ValidateCronRule(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := cron.ParseStandard(v)
	return err == nil
}

// ValidateUserRole validates the user role
func ValidateUserRole(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseUserRole(v)
	return err == nil
}

// ValidateUserStatue validates the user status
func ValidateUserStatue(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseUserStatus(v)
	return err == nil
}

// ValidatePassword validates the password
func ValidatePassword(field validator.FieldLevel) bool {
	password := field.Field().String()
	return pwdvalidate.Validate(password, consts.PwdStrength) == nil
}

// ValidateEmail validates the email
func ValidateEmail(field validator.FieldLevel) bool {
	email := field.Field().String()
	return consts.RegexEmail.MatchString(email)
}

// ValidateUsername validates the username
func ValidateUsername(field validator.FieldLevel) bool {
	username := field.Field().String()
	return consts.RegexUsername.MatchString(username)
}

// ValidateRepository validates the repository name
func ValidateRepository(field validator.FieldLevel) bool {
	return ValidateRepositoryRaw(field.Field().String())
}

// ValidateRepositoryRaw reports whether repository contains at least one "/" and
// parses as a normalized named reference; it backs the is_valid_repository tag.
func ValidateRepositoryRaw(repository string) bool {
	if len(strings.Split(repository, "/")) < 2 {
		return false
	}
	_, err := reference.ParseNormalizedNamed(repository)
	return err == nil
}

// ValidateDigest validates the digest
func ValidateDigest(field validator.FieldLevel) bool {
	dgest := field.Field().String()
	_, err := digest.Parse(dgest)
	return err == nil
}

// ValidateNamespace validates the namespace name
func ValidateNamespace(field validator.FieldLevel) bool {
	return ValidateNamespaceRaw(field.Field().String())
}

// ValidateNamespaceRaw reports whether namespace matches ^[a-z][0-9a-z-]{0,20}$
// and is at most 20 characters; it backs the is_valid_namespace tag.
func ValidateNamespaceRaw(namespace string) bool {
	return namespaceRegex.MatchString(namespace) && len(namespace) <= maxNamespace
}

// ValidateTag validates the tag
func ValidateTag(field validator.FieldLevel) bool {
	return consts.TagRegexp.MatchString(field.Field().String())
}

// ValidateTagTemplate validates that a tag template renders to a valid OCI tag.
func ValidateTagTemplate(field validator.FieldLevel) bool {
	tag, err := utils.RenderTagTemplate(field.Field().String(), tagTemplateValidationSample)
	if err != nil {
		return false
	}
	return consts.TagRegexp.MatchString(tag)
}

// ValidateBuildkitBuildArgs validates comma-separated KEY=VALUE build arguments.
func ValidateBuildkitBuildArgs(field validator.FieldLevel) bool {
	v := field.Field().String()
	if v == "" {
		return true
	}
	for arg := range strings.SplitSeq(v, ",") {
		key, _, ok := strings.Cut(arg, "=")
		if !ok || !buildkitBuildArgKeyRegex.MatchString(key) {
			return false
		}
	}
	return true
}

// ValidateVisibility validates the visibility
func ValidateVisibility(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseVisibility(v)
	return err == nil
}

// ValidateProvider validates the provider
func ValidateProvider(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseProvider(v)
	return err == nil
}

// ValidateScmCredentialType validates the ScmCredentialType
func ValidateScmCredentialType(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseScmCredentialType(v)
	return err == nil
}

// ValidateBuilderSource validates the builder source
func ValidateBuilderSource(field validator.FieldLevel) bool {
	v := field.Field().String()
	_, err := enums.ParseBuilderSource(v)
	return err == nil
}

// ValidateAvatar validates a base64 encoded image data URL.
func ValidateAvatar(field validator.FieldLevel) bool {
	return ValidateAvatarRaw(field.Field().String())
}

// ValidateAvatarRaw reports whether avatar is a supported base64 image data URL
// no larger than 2 MB decoded.
func ValidateAvatarRaw(avatar string) bool {
	if avatar == "" {
		return true
	}
	meta, payload, ok := strings.Cut(avatar, ",")
	if !ok || !strings.HasPrefix(meta, "data:image/") || !strings.HasSuffix(meta, ";base64") {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(decoded) > maxAvatarSize {
		return false
	}
	switch http.DetectContentType(decoded) {
	case "image/png", "image/jpeg", "image/webp":
		return true
	default:
		return false
	}
}

// ValidateOciPlatforms validates oci platforms
func ValidateOciPlatforms(field validator.FieldLevel) bool {
	for i := 0; i < field.Field().Len(); i++ {
		v := field.Field().Index(i).String()
		_, err := enums.ParseOciPlatform(v)
		if err != nil {
			return false
		}
	}
	return true
}

// ValidateReplicationTriggerMode validates replication trigger mode.
func ValidateReplicationTriggerMode(fl validator.FieldLevel) bool {
	v := fl.Field().String()
	return v == string(enums.ReplicationTriggerModeManual) || v == string(enums.ReplicationTriggerModeScheduled) || v == string(enums.ReplicationTriggerModeEvent)
}
