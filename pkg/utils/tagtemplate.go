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
	"bytes"
	"fmt"
	"text/template"

	"github.com/Masterminds/sprig/v3"

	"github.com/go-sigma/sigma/pkg/api"
)

// RenderTagTemplate renders a builder OCI tag template with sprig functions.
func RenderTagTemplate(tmpl string, option api.BuildTagOption) (string, error) {
	t, err := template.New("tag").Funcs(sprig.FuncMap()).Parse(tmpl)
	if err != nil {
		return "", fmt.Errorf("template parse failed: %v", err)
	}
	var buffer bytes.Buffer
	if err := t.Execute(&buffer, option); err != nil {
		return "", fmt.Errorf("execute template failed: %v", err)
	}
	return buffer.String(), nil
}
