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

package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type apiFlags struct {
	method    string
	rawFields []string
	fields    []string
	headers   []string
	input     string
	include   bool
	silent    bool
}

type apiRequest struct {
	method   string
	endpoint string
	query    url.Values
	headers  map[string]string
	body     []byte
	hasBody  bool
	include  bool
	silent   bool
}

func newAPICmd(opts *options) *cobra.Command {
	flags := &apiFlags{}
	command := &cobra.Command{
		Use:   "api <endpoint>",
		Short: "Make an authenticated request to the Sigma API",
		Long: `Make an authenticated HTTP request to the Sigma API and print the response.

The endpoint is a path relative to the configured server URL, for example
/api/v1/namespaces/ or /api/v1/users/. The default method is GET, or POST when
fields or --input are provided. Use -X/--method to override it.

Fields added with -f/--raw-field are always strings. Fields added with
-F/--field convert literal true, false, null, and integer values, and read
values from files when prefixed with @ (use @- for standard input).

When the method is GET or HEAD, or when --input is used, fields are sent as
query parameters instead of a JSON body. Use --input for complex or nested JSON
payloads.`,
		Args: cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			request, err := buildAPIRequest(flags, args[0])
			if err != nil {
				return err
			}
			return opts.executeAPIRequest(command.Context(), request)
		},
	}
	command.Flags().StringVarP(&flags.method, "method", "X", "", "HTTP method (default GET, or POST with fields or --input)")
	command.Flags().StringArrayVarP(&flags.rawFields, "raw-field", "f", nil, "Add a string parameter in key=value format")
	command.Flags().StringArrayVarP(&flags.fields, "field", "F", nil, "Add a typed parameter in key=value format (use @<path> or @- to read value from file or stdin)")
	command.Flags().StringArrayVarP(&flags.headers, "header", "H", nil, "Add an HTTP request header in key:value format")
	command.Flags().StringVar(&flags.input, "input", "", "Read request body from file (use - for standard input)")
	command.Flags().BoolVarP(&flags.include, "include", "i", false, "Include HTTP response status line and headers in the output")
	command.Flags().BoolVar(&flags.silent, "silent", false, "Do not print the response body")
	return command
}

func buildAPIRequest(flags *apiFlags, rawEndpoint string) (*apiRequest, error) {
	endpointURL, err := parseAPIEndpoint(rawEndpoint)
	if err != nil {
		return nil, err
	}

	fields, err := parseFields(flags.rawFields, flags.fields)
	if err != nil {
		return nil, err
	}
	headers, err := parseHeaders(flags.headers)
	if err != nil {
		return nil, err
	}

	method := strings.ToUpper(strings.TrimSpace(flags.method))
	if method == "" {
		if len(fields) > 0 || flags.input != "" {
			method = http.MethodPost
		} else {
			method = http.MethodGet
		}
	}
	if strings.ContainsAny(method, " \t\r\n") {
		return nil, fmt.Errorf("invalid HTTP method %q", flags.method)
	}

	hasInput := flags.input != ""
	useQuery := len(fields) > 0 && (hasInput || method == http.MethodGet || method == http.MethodHead)
	if useQuery {
		query := endpointURL.Query()
		for key, value := range fields {
			query.Add(key, formatQueryValue(value))
		}
		endpointURL.RawQuery = query.Encode()
	}

	var body []byte
	hasBody := false
	if hasInput {
		body, err = readInput(flags.input)
		if err != nil {
			return nil, err
		}
		hasBody = true
	} else if len(fields) > 0 && !useQuery {
		body, err = json.Marshal(fields)
		if err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
		hasBody = true
	}

	if hasBody {
		if _, ok := headers["Content-Type"]; !ok {
			headers["Content-Type"] = "application/json"
		}
	}
	if _, ok := headers["Accept"]; !ok {
		headers["Accept"] = "application/json"
	}

	return &apiRequest{
		method:   method,
		endpoint: endpointURL.EscapedPath(),
		query:    endpointURL.Query(),
		headers:  headers,
		body:     body,
		hasBody:  hasBody,
		include:  flags.include,
		silent:   flags.silent,
	}, nil
}

func parseAPIEndpoint(rawEndpoint string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawEndpoint)
	if trimmed == "" {
		return nil, fmt.Errorf("endpoint is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("parse endpoint: %w", err)
	}
	if parsed.IsAbs() || parsed.Host != "" {
		return nil, fmt.Errorf("endpoint must be a path relative to the server URL")
	}
	path := parsed.EscapedPath()
	if path == "" {
		return nil, fmt.Errorf("endpoint path is required")
	}
	if !strings.HasPrefix(path, "/") {
		parsed.Path = "/" + strings.TrimPrefix(parsed.Path, "/")
		if parsed.RawPath != "" {
			parsed.RawPath = "/" + strings.TrimPrefix(parsed.RawPath, "/")
		}
	}
	return parsed, nil
}

func parseFields(rawFields, fields []string) (map[string]any, error) {
	result := make(map[string]any, len(rawFields)+len(fields))
	for _, item := range rawFields {
		key, value, err := parseKeyValue(item)
		if err != nil {
			return nil, fmt.Errorf("invalid raw field: %w", err)
		}
		result[key] = value
	}
	for _, item := range fields {
		key, value, err := parseKeyValue(item)
		if err != nil {
			return nil, fmt.Errorf("invalid field: %w", err)
		}
		parsed, err := parseFieldValue(value)
		if err != nil {
			return nil, fmt.Errorf("invalid field %q: %w", key, err)
		}
		result[key] = parsed
	}
	return result, nil
}

func parseKeyValue(item string) (string, string, error) {
	key, value, ok := strings.Cut(item, "=")
	if !ok {
		return "", "", fmt.Errorf("%q must be in key=value format", item)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", "", fmt.Errorf("%q has an empty key", item)
	}
	return key, value, nil
}

func parseFieldValue(value string) (any, error) {
	if path, ok := strings.CutPrefix(value, "@"); ok {
		if path == "" {
			return nil, fmt.Errorf("missing file path after @")
		}
		data, err := readInput(path)
		if err != nil {
			return nil, err
		}
		return string(data), nil
	}
	switch value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	if number, err := strconv.ParseInt(value, 10, 64); err == nil {
		return number, nil
	}
	return value, nil
}

func readInput(path string) ([]byte, error) {
	if path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return data, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read input file %q: %w", path, err)
	}
	return data, nil
}

func parseHeaders(values []string) (map[string]string, error) {
	headers := make(map[string]string, len(values))
	for _, item := range values {
		key, value, ok := strings.Cut(item, ":")
		if !ok {
			return nil, fmt.Errorf("invalid header %q: must be in key:value format", item)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("invalid header %q: empty name", item)
		}
		headers[http.CanonicalHeaderKey(key)] = strings.TrimLeft(value, " \t")
	}
	return headers, nil
}

func formatQueryValue(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case bool:
		return strconv.FormatBool(value)
	case int64:
		return strconv.FormatInt(value, 10)
	default:
		return fmt.Sprint(value)
	}
}

func (opts *options) executeAPIRequest(ctx context.Context, request *apiRequest) error {
	requestURL := opts.client.baseURL + request.endpoint
	if encoded := request.query.Encode(); encoded != "" {
		requestURL += "?" + encoded
	}

	req := opts.client.cli.R().
		SetContext(ctx).
		SetMethodGetAllowPayload(true).
		SetMethodDeleteAllowPayload(true)
	for key, value := range request.headers {
		req.SetHeader(key, value)
	}
	if request.hasBody {
		req.SetBody(request.body)
	}
	if opts.client.username != "" || opts.client.password != "" {
		req.SetBasicAuth(opts.client.username, opts.client.password)
	}

	response, err := req.Execute(request.method, requestURL)
	if err != nil {
		return err
	}
	data := response.Bytes()
	if response.StatusCode() < http.StatusOK || response.StatusCode() >= http.StatusMultipleChoices {
		return fmt.Errorf("%s %s: HTTP %d: %s", request.method, request.endpoint, response.StatusCode(), formatErrorBody(data))
	}

	var output bytes.Buffer
	if request.include {
		fmt.Fprintf(&output, "%s %s\r\n", response.Proto(), response.Status())
		if err := response.Header().Write(&output); err != nil {
			return fmt.Errorf("write response headers: %w", err)
		}
		output.WriteString("\r\n")
	}
	if !request.silent {
		output.Write(formatAPIResponseBody(data))
	}
	if output.Len() == 0 {
		return nil
	}
	_, err = os.Stdout.Write(output.Bytes())
	return err
}

func formatAPIResponseBody(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	pretty := jsontext.Value(data).Clone()
	if pretty.Indent(jsontext.WithIndent("  ")) == nil {
		return append(pretty, '\n')
	}
	return data
}
