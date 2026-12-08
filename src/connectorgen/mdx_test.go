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
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/conduitio/yaml/v3"
)

func TestEscapeMDXText(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"comparison in prose", "the same and L <= size <= E. The", "the same and L &lt;= size &lt;= E. The"},
		{"less than space", "a < b", "a &lt; b"},
		{"less than digit", "x<5", "x&lt;5"},
		{"trailing less than", "end <", "end &lt;"},
		{"less than before a word", "size <max here", "size &lt;max here"},
		{"html tag shown as text", `see <br/> and <a href="x">y</a>`, `see &lt;br/> and &lt;a href="x">y&lt;/a>`},
		{"comment removed", "a <!-- c --> b", "a  b"},
		{"multi-line comment removed", "a <!--\nc\n--> b", "a  b"},
		{"url autolink", "see <https://x.example/a_b?q=(1)>.", `see [https://x.example/a_b?q=(1)](https://x.example/a_b?q=%281%29).`},
		{"email autolink", "mail <a@b.example>", "mail [a@b.example](mailto:a@b.example)"},
		{"braces", "set {x} and }", "set &#123;x&#125; and &#125;"},
		{"inline code untouched", "records in `<path>.committed` and `a <= b`", "records in `<path>.committed` and `a <= b`"},
		{"code span across lines", "x `a\n<= {b}` y < z", "x `a <= {b}` y &lt; z"},
		{"code span across list lines", "- x `a  \n  <= b` y", "- x `a   <= b` y"},
		{"code span across quote lines", "> x `a\n> {b}`", "> x `a {b}`"},
		{"lone backtick", "a ` b < c", "a ` b &lt; c"},
		{"double backtick span", "``a ` <b`` and <c", "``a ` <b`` and &lt;c"},
		{"unequal backtick runs", "``a` <b", "``a` &lt;b"},
		{"backslash before backtick", "\\`a <b`", "\\`a &lt;b`"},
		{"backslash escapes kept", `\< \{ \}`, `\< \{ \}`},
		{"fenced block untouched", "before a < b\n```\nif a <= b {}\n```\nafter c < d\n", "before a &lt; b\n```\nif a <= b {}\n```\nafter c &lt; d\n"},
		{"backtick fence inside tilde fence", "~~~\n```\n<a\n~~~\n<b", "~~~\n```\n<a\n~~~\n&lt;b"},
		{"tilde fence inside backtick fence", "```\n~~~\n<a\n```\n<b", "```\n~~~\n<a\n```\n&lt;b"},
		{"short fence does not close a long one", "````\n```\n<a\n````\n<b", "````\n```\n<a\n````\n&lt;b"},
		{"unclosed fence runs to the end", "```\n<a {b}\n", "```\n<a {b}\n"},
		{"info string untouched", "```go {title=\"<x>\"}\nx\n```", "```go {title=\"<x>\"}\nx\n```"},
		{"fence in a blockquote", "> ```\n> <a\n> ```\n> <b", "> ```\n> <a\n> ```\n> &lt;b"},
		{"indented code is prose in MDX", "p\n\n    <a", "p\n\n    &lt;a"},
		{"esm keywords", "export data\n\nimport x\n\nexported <y", "&#101;xport data\n\n&#105;mport x\n\nexported &lt;y"},
		{"table cell splits code", "| `x | y<` |\n|--|--|", "| `x | y&lt;` |\n|--|--|"},
		{"mdx-code-block fence", "```mdx-code-block\n<X/>\n```", "```mdx-code-block \n<X/>\n```"},
		{"comment inside code untouched", "`<!-- c -->`", "`<!-- c -->`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escapeMDXText(tt.in); got != tt.want {
				t.Fatalf("escapeMDXText(%q)\n got %q\nwant %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEscapeMDXInline(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Meroxa, Inc.", "Meroxa, Inc."},
		{"conduit-connector-postgres_v0.1.0_Linux_x86_64.tar.gz", "conduit-connector-postgres_v0.1.0_Linux_x86_64.tar.gz"},
		{"_lead and trail_", `\_lead and trail\_`},
		{"<X/> {y} *z* [l](u) `c` # ~s~ | !", `\<X/\> \{y\} \*z\* \[l\](u) \` + "`c\\`" + ` \# \~s\~ \| \!`},
		{"a\nb\tc", "a b c"},
		{`back\slash & amp`, `back\\slash \& amp`},
	}
	for _, tt := range tests {
		if got := escapeMDXInline(tt.in); got != tt.want {
			t.Errorf("escapeMDXInline(%q)\n got %q\nwant %q", tt.in, got, tt.want)
		}
	}
}

func TestYAMLString(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{"A Kafka plugin.", `"A Kafka plugin."`},
		{`say "hi" \ bye`, `"say \"hi\" \\ bye"`},
		{"two\nlines\ttab", `"two\nlines\ttab"`},
		{"ctl\x01\x7f\u0085\ufeff", `"ctl\u0001\u007F` + "\u0085" + `\uFEFF"`},
		{nil, `""`},
		{42, `"42"`},
	}
	for _, tt := range tests {
		if got := yamlString(tt.in); got != tt.want {
			t.Errorf("yamlString(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

// adversarialDescriptions are connector descriptions that broke, or could
// break, the site build or render wrongly. The compile test runs each through
// the site's MDX pipeline. Add the input of any future build failure here.
var adversarialDescriptions = []string{
	"the same and L <= size <= E. The",
	"size <max here and a <b> tag and <br/>",
	"a comment <!-- c --> and\n<!--\nmulti-line\n-->\n\nafter",
	"autolinks <https://example.com/a_b?x=1&y=(2)> <mailto:foo@bar.example> <foo@bar.example.com>",
	"braces {x} and {{ y }} and } and {",
	"records in `<path>.committed` and `a <= b`",
	"multi-line `code\n<= {span}` and after < it",
	"- item `a\n  <= b` end\n- next <c",
	"lone ` backtick then < x",
	"``code with ` inside <x`` and <y",
	"``a` unequal <runs",
	"\\`not code <a` b",
	"~~~\n```\n<a {b}\n~~~\n<after>",
	"```\n~~~\n<a\n```\n<after>",
	"````\n```\n<a\n````\n<after>",
	"> ```\n> <a\n> ```\n> <b",
	"- x\n\n  ```\n  <a\n  ```\n- <y",
	"```go\nif a <= b { return }\n```",
	"unclosed\n\n```\n<a {b}\n",
	"export data to X\n\nimport x from 'y'\n\n  export indented",
	"\\< \\{ \\} already escaped",
	"| a | b |\n|---|---|\n| `x\\|<y` | {z} |",
	"| `x | y<` |\n|--|--|",
	"<div>\n<p>hi</p>\n</div>",
	"[a {b}](https://x.example/{c}) and ![img <x>](https://x.example/i.png)",
	"&lt; and &amp; and &#123;",
	"```mdx-code-block\n<Evil/>\n```",
	"````mdx-code-block\n{1+1}\n````",
	"`a\\`<b",
	"para\n\n    <four spaces>",
	"## Heading {#id}",
	"<http://foo.bar.`baz>`",
	"`<http://x.example>`",
	"a <!-- `x --> `y`",
	"key:value and :::note and :smile:",
}

// adversarialValues are used as summary, author and asset names.
var adversarialValues = []string{
	`Acme "Quotes" \ back`,
	`<Evil/> {expr} & co`,
	"multi\nline\tauthor",
	"*star* _under_ [link](x) `tick`",
	"# hash ~strike~ | pipe !bang",
	"ünïcödé \u2013 \u2028 sep",
	"export default x",
	"<!-- c -->",
	"}{",
	"ctl\x01\x7f",
}

// TestPagesCompileWithDocusaurus generates every connector page from the
// committed registry data, plus pages for made-up connectors whose metadata is
// adversarial, and compiles them, and every description, with the site's own
// Docusaurus MDX pipeline (mdxcheck/check.mjs). It needs the site's
// node_modules (`yarn install` in the repository root). Without them it skips,
// unless CONNECTORGEN_REQUIRE_MDX is set, as CI sets it.
func TestPagesCompileWithDocusaurus(t *testing.T) {
	siteDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("node"); err != nil {
		skipOrFail(t, "node is not on PATH")
	}
	if _, err := os.Stat(filepath.Join(siteDir, "node_modules/@docusaurus/mdx-loader")); err != nil {
		skipOrFail(t, "site node_modules missing; run `yarn install --frozen-lockfile` in the repository root")
	}

	tmp := t.TempDir()
	var pages []map[string]any
	fragments := map[string]string{}

	// Real data.
	realOut := filepath.Join(tmp, "real")
	connectorsFile := filepath.Join(siteDir, "static/connectors.json")
	specsDir := filepath.Join(siteDir, "static/connectors")
	cmd := NewCommandDocs(connectorsFile, specsDir, realOut)
	if err := cmd.Execute(context.Background()); err != nil {
		t.Fatalf("generating pages: %v", err)
	}
	realPages, realDescriptions := expectedPages(t, cmd)
	if len(realPages) == 0 {
		t.Fatal("no connector pages generated from the committed registry data")
	}
	pages = append(pages, realPages...)
	for name, d := range realDescriptions {
		fragments[name] = d
	}

	// Made-up connectors with adversarial metadata.
	evil := writeAdversarialRegistry(t, filepath.Join(tmp, "evil"))
	cmd = NewCommandDocs(evil.connectorsFile, evil.specsDir, filepath.Join(tmp, "evil-out"))
	if err := cmd.Execute(context.Background()); err != nil {
		t.Fatalf("generating adversarial pages: %v", err)
	}
	evilPages, _ := expectedPages(t, cmd)
	pages = append(pages, evilPages...)
	for i, d := range adversarialDescriptions {
		fragments[fmt.Sprintf("adversarial %02d", i)] = d
	}

	names := make([]string, 0, len(fragments))
	for name := range fragments {
		names = append(names, name)
	}
	sort.Strings(names)
	frags := make([]map[string]any, 0, len(names))
	for _, name := range names {
		frags = append(frags, map[string]any{
			"name":   name,
			"input":  fragments[name],
			"output": escapeMDXText(fragments[name]),
		})
	}

	manifest := filepath.Join(tmp, "manifest.json")
	b, err := json.Marshal(map[string]any{"siteDir": siteDir, "pages": pages, "fragments": frags})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, b, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("node", "mdxcheck/check.mjs", manifest).CombinedOutput()
	t.Logf("mdxcheck:\n%s", out)
	if err != nil {
		t.Fatalf("pages or descriptions do not compile or render as written: %v", err)
	}
}

func skipOrFail(t *testing.T, reason string) {
	t.Helper()
	if os.Getenv("CONNECTORGEN_REQUIRE_MDX") != "" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}

// expectedPages lists the pages cmd generated, with the front matter, author and
// asset names each should render, and returns every description it used, keyed
// by connector and version.
func expectedPages(t *testing.T, cmd *CommandDocs) ([]map[string]any, map[string]string) {
	t.Helper()
	b, err := os.ReadFile(cmd.connectorsFile)
	if err != nil {
		t.Fatal(err)
	}
	var repos []Repository
	if err := json.Unmarshal(b, &repos); err != nil {
		t.Fatal(err)
	}
	var pages []map[string]any
	descriptions := map[string]string{}
	for i, repo := range repos {
		specs := cmd.loadSpecifications(repo)
		name := getConnectorName(specs)
		if name == "" {
			continue
		}
		for version, s := range specs {
			if d := asString(specField(s, "description")); d != "" {
				descriptions[repo.NameWithOwner+"@"+version] = d
			}
		}
		latest := specs["latest"]
		var assets []string
		for _, rel := range repo.Releases {
			if rel.IsLatest {
				for _, a := range rel.Assets {
					assets = append(assets, oneLine(a.Name))
				}
			}
		}
		page := map[string]any{
			"file": filepath.Join(cmd.outputFolder, fmt.Sprintf("%v-%v.mdx", i+1, name)),
			"expect": map[string]any{
				"title":       name,
				"description": asString(specField(latest, "summary")),
				"author":      oneLine(asString(specField(latest, "author"))),
			},
		}
		if len(assets) > 0 {
			page["expect"].(map[string]any)["assets"] = assets
		}
		pages = append(pages, page)
	}
	return pages, descriptions
}

func specField(specs any, field string) any {
	m, _ := specs.(map[string]any)
	spec, _ := m["specification"].(map[string]any)
	return spec[field]
}

// oneLine is what a one-line inline value renders as: escapeMDXInline turns
// line breaks and tabs into spaces.
func oneLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
}

type registryFiles struct{ connectorsFile, specsDir string }

// writeAdversarialRegistry writes a connectors.json and connector.yaml files for
// made-up connectors whose summary, author, asset names and description are
// adversarial.
func writeAdversarialRegistry(t *testing.T, dir string) registryFiles {
	t.Helper()
	var repos []Repository
	for i, v := range adversarialValues {
		repo := fmt.Sprintf("acme/conduit-connector-evil%d", i)
		repos = append(repos, Repository{
			NameWithOwner: repo,
			URL:           "https://github.com/" + repo,
			Releases: []Release{{
				TagName:  "v1.0.0",
				IsLatest: true,
				Assets: []Asset{{
					Name:            v,
					BrowserDownload: "https://github.com/" + repo + "/releases/download/v1.0.0/" + fmt.Sprint(i) + " (x).tar.gz",
				}},
			}},
		})
		spec := map[string]any{
			"version": "1.0",
			"specification": map[string]any{
				"name":        fmt.Sprintf("evil%d", i),
				"summary":     v,
				"description": adversarialDescriptions[i%len(adversarialDescriptions)],
				"version":     "v1.0.0",
				"author":      v,
			},
		}
		b, err := yaml.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		specDir := filepath.Join(dir, "specs", "github.com", repo+"@v1.0.0")
		if err := os.MkdirAll(specDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(specDir, "connector.yaml"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := json.Marshal(repos)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "connectors.json")
	if err := os.WriteFile(f, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return registryFiles{connectorsFile: f, specsDir: filepath.Join(dir, "specs")}
}
