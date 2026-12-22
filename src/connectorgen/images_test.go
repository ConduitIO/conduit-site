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

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAbsolutizeImages(t *testing.T) {
	const raw = "https://raw.githubusercontent.com/acme/conduit-connector-x/v1.2.3/"
	tests := []struct{ name, in, want string }{
		{"relative image", "![app](docs/app.png)", "![app](" + raw + "docs/app.png)"},
		{"dot slash", "![app](./docs/app.png)", "![app](" + raw + "docs/app.png)"},
		{"repository root", "![app](/docs/app.png)", "![app](" + raw + "docs/app.png)"},
		{"with title", `![app](docs/app.png "App")`, "![app](" + raw + `docs/app.png "App")`},
		{"indented in a list", "1. step\n\n    ![app](docs/app.png)", "1. step\n\n    ![app](" + raw + "docs/app.png)"},
		{"two images", "![a](a.png) and ![b](b.png)", "![a](" + raw + "a.png) and ![b](" + raw + "b.png)"},
		{"reference definition", "![a][r] ![b][r]\n\n[r]: docs/a.png", "![a][r] ![b][r]\n\n[r]: " + raw + "docs/a.png"},
		{"parent segment inside the repository", "![a](docs/../img/a.png)", "![a](" + raw + "img/a.png)"},
		{"dot segments", "![a](./docs/./a.png)", "![a](" + raw + "docs/a.png)"},
		{"rooted parent segment stays at the root", "![a](/../a.png)", "![a](" + raw + "a.png)"},
		{"above the repository root kept", "![a](../a.png)", "![a](../a.png)"},
		{"far above the repository root kept", "![a](docs/../../x/a.png)", "![a](docs/../../x/a.png)"},
		{"repository root itself kept", "![a](docs/..)", "![a](docs/..)"},
		{"absolute URL kept", "![a](https://example.com/a.png)", "![a](https://example.com/a.png)"},
		{"data URI kept", "![a](data:image/png;base64,AAAA)", "![a](data:image/png;base64,AAAA)"},
		{"protocol-relative kept", "![a](//example.com/a.png)", "![a](//example.com/a.png)"},
		{"anchor kept", "![a](#top)", "![a](#top)"},
		{"link kept", "[guide](docs/guide.md)", "[guide](docs/guide.md)"},
		{"code span kept", "`![a](docs/a.png)`", "`![a](docs/a.png)`"},
		{"fenced code kept", "```\n![a](docs/a.png)\n```", "```\n![a](docs/a.png)\n```"},
		{"no images", "plain text", "plain text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := absolutizeImages(tt.in, "acme", "conduit-connector-x", "v1.2.3"); got != tt.want {
				t.Fatalf("absolutizeImages(%q)\n got %q\nwant %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestLoadSpecificationsAbsolutizesImages checks that a page's description, as
// the generator loads it, carries no repository-relative image: Docusaurus fails
// the build on one (Salesforce v0.5.5, docs/connected_app.png).
func TestLoadSpecificationsAbsolutizesImages(t *testing.T) {
	dir := t.TempDir()
	specDir := filepath.Join(dir, "github.com", "acme", "conduit-connector-x@v1.2.3")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yml := "version: \"1.0\"\nspecification:\n  name: x\n  description: |\n    Setup:\n\n    ![Connected App](docs/connected_app.png)\n"
	if err := os.WriteFile(filepath.Join(specDir, "connector.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := NewCommandDocs("", dir, "")
	specs := cmd.loadSpecifications(Repository{
		NameWithOwner: "acme/conduit-connector-x",
		Releases:      []Release{{TagName: "v1.2.3", IsLatest: true}},
	})
	d := asString(specField(specs["latest"], "description"))
	want := "![Connected App](https://raw.githubusercontent.com/acme/conduit-connector-x/v1.2.3/docs/connected_app.png)"
	if !strings.Contains(d, want) {
		t.Fatalf("description %q does not contain %q", d, want)
	}
}
