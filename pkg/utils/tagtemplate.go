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
	"strconv"
	"strings"
	"text/template"

	"github.com/Masterminds/sprig/v3"

	"github.com/go-sigma/sigma/pkg/api"
)

// maxTagTemplateLength matches the maximum length of an OCI tag accepted by
// consts.TagRegexp. Rendering stops as soon as the output exceeds this bound so
// user-supplied templates cannot allocate unbounded memory.
const maxTagTemplateLength = 128

// tagTemplateFuncNames is the allowlist of pure sprig functions exposed to tag
// templates. Tag templates are user-supplied and rendered by unauthenticated APIs,
// so functions that read the process environment (env, expandenv), touch the
// network (getHostByName), access files, perform crypto, or allocate based on
// user-controlled counts are intentionally omitted from the full sprig map.
var tagTemplateFuncNames = []string{
	// Date and time
	"now", "date", "dateInZone", "dateModify", "duration", "htmlDate",
	"htmlDateInZone", "mustDateModify", "mustToDate", "toDate", "unixEpoch",

	// Strings
	"trim", "trimAll", "trimSuffix", "trimPrefix", "upper", "lower", "title",
	"untitle", "substr", "nospace", "initials", "swapcase", "snakecase",
	"camelcase", "kebabcase", "contains", "hasPrefix", "hasSuffix", "quote",
	"squote", "cat", "replace", "plural", "toString", "atoi", "int",
	"toDecimal", "split", "splitList", "splitn", "toStrings", "join",
	"sortAlpha",

	// Collections and defaults
	"default", "empty", "coalesce", "all", "any", "compact", "ternary",

	// Math
	"add", "sub", "mul", "div", "mod", "max", "min", "ceil", "floor", "round",
}

// tagTemplateFuncs is the safe function map used to render tag templates.
var tagTemplateFuncs = newTagTemplateFuncs()

func newTagTemplateFuncs() template.FuncMap {
	sprigFuncs := sprig.FuncMap()
	funcs := make(template.FuncMap, len(tagTemplateFuncNames)+1)
	for _, name := range tagTemplateFuncNames {
		if fn, ok := sprigFuncs[name]; ok {
			funcs[name] = fn
		}
	}
	// printf is a text/template builtin; override it with a wrapper that rejects
	// width and precision values large enough to allocate unbounded memory.
	funcs["printf"] = boundedSprintf
	return funcs
}

// boundedSprintf formats using a restricted width and precision so a template
// cannot request a huge allocation through format directives such as %999999999s.
func boundedSprintf(format string, args ...any) (string, error) {
	if !validFormatString(format) {
		return "", fmt.Errorf("format string width or precision exceeds %d", maxTagTemplateLength)
	}
	return fmt.Sprintf(format, args...), nil
}

func validFormatString(format string) bool {
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		if i >= len(format) || format[i] == '%' {
			continue
		}
		for i < len(format) && strings.IndexByte("+-# 0", format[i]) >= 0 {
			i++
		}
		// Dynamic width or precision can come from an arbitrary integer argument.
		if i < len(format) && format[i] == '*' {
			return false
		}
		start := i
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}
		if !validFormatNumber(format[start:i]) {
			return false
		}
		if i < len(format) && format[i] == '.' {
			i++
			if i < len(format) && format[i] == '*' {
				return false
			}
			start = i
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
			if !validFormatNumber(format[start:i]) {
				return false
			}
		}
	}
	return true
}

func validFormatNumber(s string) bool {
	if s == "" {
		return true
	}
	n, err := strconv.Atoi(s)
	return err == nil && n <= maxTagTemplateLength
}

type boundedWriter struct {
	buffer bytes.Buffer
	limit  int
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if len(p) > w.limit {
		return 0, fmt.Errorf("rendered tag exceeds %d bytes", maxTagTemplateLength)
	}
	w.limit -= len(p)
	return w.buffer.Write(p)
}

// RenderTagTemplate renders a builder OCI tag template using a safe allowlist of
// sprig functions.
func RenderTagTemplate(tmpl string, option api.BuildTagOption) (string, error) {
	t, err := template.New("tag").Funcs(tagTemplateFuncs).Parse(tmpl)
	if err != nil {
		return "", fmt.Errorf("template parse failed: %w", err)
	}
	writer := &boundedWriter{limit: maxTagTemplateLength}
	if err := t.Execute(writer, option); err != nil {
		return "", fmt.Errorf("execute template failed: %w", err)
	}
	return writer.buffer.String(), nil
}
