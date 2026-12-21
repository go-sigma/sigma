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

import "testing"

func TestNewStringReturnsOrderedULID(t *testing.T) {
	previous := NewString()
	if len(previous) != 26 {
		t.Fatalf("ulid length = %d, want 26", len(previous))
	}
	if _, err := Parse(previous); err != nil {
		t.Fatalf("parse ulid: %v", err)
	}

	for range 1000 {
		current := NewString()
		if _, err := Parse(current); err != nil {
			t.Fatalf("parse ulid: %v", err)
		}
		if current <= previous {
			t.Fatalf("ulid order is not increasing: current=%s previous=%s", current, previous)
		}
		previous = current
	}
}

func TestIDValueScanRoundTrip(t *testing.T) {
	id := NewString()
	value, err := id.Value()
	if err != nil {
		t.Fatalf("value: %v", err)
	}
	raw, ok := value.([]byte)
	if !ok {
		t.Fatalf("value type = %T, want []byte", value)
	}
	if len(raw) != 16 {
		t.Fatalf("value length = %d, want 16", len(raw))
	}

	var decoded ID
	if err := decoded.Scan(raw); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if decoded != id {
		t.Fatalf("round trip = %s, want %s", decoded, id)
	}

	var empty ID
	if err := empty.Scan([]byte{}); err != nil {
		t.Fatalf("scan empty: %v", err)
	}
	if empty != "" {
		t.Fatalf("empty scan = %q, want empty", empty)
	}
}
