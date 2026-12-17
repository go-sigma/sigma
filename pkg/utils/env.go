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

import "strings"

const redactedEnvValue = "***"

// sensitiveEnvMarkers are key fragments whose values must not be written to logs.
var sensitiveEnvMarkers = []string{
	"TOKEN",
	"PASSWORD",
	"PASSWD",
	"SECRET",
	"PRIVATE_KEY",
	"AUTHORIZATION",
	"API_KEY",
	"ACCESS_KEY",
	"SSH_KEY",
	"CREDENTIAL",
}

// RedactEnv returns a copy of env with sensitive KEY=VALUE entries masked. The input slice is not
// modified.
func RedactEnv(env []string) []string {
	if env == nil {
		return nil
	}
	redacted := make([]string, len(env))
	for idx, item := range env {
		key, _, ok := strings.Cut(item, "=")
		if !ok || !isSensitiveEnvKey(key) {
			redacted[idx] = item
			continue
		}
		redacted[idx] = key + "=" + redactedEnvValue
	}
	return redacted
}

func isSensitiveEnvKey(key string) bool {
	upper := strings.ToUpper(key)
	// SCM_CREDENTIAL_TYPE is the credential kind (none/token/username/ssh), not a secret value.
	if upper == "SCM_CREDENTIAL_TYPE" {
		return false
	}
	for _, marker := range sensitiveEnvMarkers {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return strings.HasSuffix(upper, "_KEY")
}
