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

package ulid

import (
	"database/sql/driver"
	"fmt"

	"github.com/oklog/ulid/v2"
)

// ID is a ULID stored as its canonical 26-character string in Go and as a
// 16-byte binary value in the database.
type ID string

// NewString returns a time-ordered ULID string.
func NewString() ID {
	return ID(ulid.Make().String())
}

// Parse parses a ULID string.
func Parse[T ~string](s T) (ulid.ULID, error) {
	return ulid.ParseStrict(string(s))
}

// String implements fmt.Stringer.
func (id ID) String() string {
	return string(id)
}

// Value implements driver.Valuer, encoding the ULID as 16 raw bytes.
func (id ID) Value() (driver.Value, error) {
	if id == "" {
		return make([]byte, len(ulid.ULID{})), nil
	}
	u, err := Parse(id)
	if err != nil {
		return nil, fmt.Errorf("invalid ulid %q: %w", id, err)
	}
	return u.MarshalBinary()
}

// Scan implements sql.Scanner, decoding 16 raw bytes into the canonical ULID string.
func (id *ID) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*id = ""
		return nil
	case []byte:
		if len(v) == 0 {
			*id = ""
			return nil
		}
		if len(v) == len(ulid.ULID{}) {
			var u ulid.ULID
			if err := u.UnmarshalBinary(v); err != nil {
				return err
			}
			if u == (ulid.ULID{}) {
				*id = ""
				return nil
			}
			*id = ID(u.String())
			return nil
		}
		if len(v) == ulid.EncodedSize {
			return id.Scan(string(v))
		}
		return fmt.Errorf("invalid ulid byte length %d", len(v))
	case string:
		if v == "" {
			*id = ""
			return nil
		}
		u, err := Parse(v)
		if err != nil {
			return err
		}
		*id = ID(u.String())
		return nil
	default:
		return fmt.Errorf("cannot scan %T into ulid.ID", src)
	}
}

// Values converts string IDs into []driver.Valuer for gorm field queries.
func Values(ids []string) []driver.Valuer {
	values := make([]driver.Valuer, len(ids))
	for i, id := range ids {
		values[i] = ID(id)
	}
	return values
}

// Ptr converts an optional string ID into an optional ID.
func Ptr(s *string) *ID {
	if s == nil {
		return nil
	}
	id := ID(*s)
	return &id
}

// StringPtr converts an optional ID into an optional string.
func StringPtr(id *ID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

// IDs converts string IDs into ID values for query parameters.
func IDs(ids []string) []ID {
	if ids == nil {
		return nil
	}
	values := make([]ID, len(ids))
	for i, id := range ids {
		values[i] = ID(id)
	}
	return values
}

// Strings converts ID values into strings.
func Strings(ids []ID) []string {
	if ids == nil {
		return nil
	}
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = string(id)
	}
	return values
}
