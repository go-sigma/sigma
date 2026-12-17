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

package config

import (
	"fmt"
	"math"
	"strings"

	"github.com/dustin/go-humanize"
	"gopkg.in/yaml.v3"
)

// ByteSize is a byte count that can be configured either as a plain number of bytes or as a
// human-readable size string such as 4GiB.
type ByteSize int64

// Bytes returns the byte count as int64.
func (b ByteSize) Bytes() int64 {
	return int64(b)
}

// UnmarshalText parses a byte size from an environment override such as 4GiB.
func (b *ByteSize) UnmarshalText(text []byte) error {
	parsed, err := ParseByteSize(string(text))
	if err != nil {
		return err
	}
	*b = parsed
	return nil
}

// UnmarshalYAML parses a plain byte count or a human-readable byte size string.
func (b *ByteSize) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("byte size must be a scalar")
	}
	return b.UnmarshalText([]byte(value.Value))
}

// ParseByteSize parses values such as 0, 1048576 or 4GiB into a ByteSize.
func ParseByteSize(raw string) (ByteSize, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("byte size is empty")
	}
	value, err := humanize.ParseBytes(raw)
	if err != nil {
		return 0, fmt.Errorf("parse byte size %q: %w", raw, err)
	}
	if value > math.MaxInt64 {
		return 0, fmt.Errorf("byte size %q overflows int64", raw)
	}
	return ByteSize(value), nil
}
