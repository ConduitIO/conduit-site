// Copyright © 2026 Meroxa, Inc.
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

import "testing"

func TestEscapeMDXText(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"comparison in prose", "the same and L <= size <= E. The", "the same and L &lt;= size &lt;= E. The"},
		{"less than space", "a < b", "a &lt; b"},
		{"less than digit", "x<5", "x&lt;5"},
		{"trailing less than", "end <", "end &lt;"},
		{"inline code untouched", "records in `<path>.committed` and `a <= b`", "records in `<path>.committed` and `a <= b`"},
		{"html tag untouched", "see <br/> and <a href=\"x\">y</a> and <!-- c -->", "see <br/> and <a href=\"x\">y</a> and <!-- c -->"},
		{"fenced block untouched", "before a < b\n```\nif a <= b {}\n```\nafter c < d\n", "before a &lt; b\n```\nif a <= b {}\n```\nafter c &lt; d\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escapeMDXText(tt.in); got != tt.want {
				t.Fatalf("escapeMDXText(%q)\n got %q\nwant %q", tt.in, got, tt.want)
			}
		})
	}
}
