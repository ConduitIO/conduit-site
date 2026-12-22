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
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// rawContentBase is where GitHub serves a repository's files at a tag.
const rawContentBase = "https://raw.githubusercontent.com/"

// uriScheme matches the scheme of an absolute URI ("https:", "data:").
var uriScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// absolutizeImages rewrites the destination of every image in a connector's
// Markdown description that points into the connector's repository, so that it
// points at the file on raw.githubusercontent.com at the release's tag.
//
// A description is usually the connector's README, where an image such as
// ![x](docs/app.png) resolves against the repository on GitHub. On the site
// the same path resolves against the generated page, and Docusaurus fails the
// whole build when the file is not there (Salesforce v0.5.5). A destination is
// rewritten when it has no URI scheme and does not start with "#" or "//":
// "docs/a.png" and "./docs/a.png" resolve against the repository root, as the
// description is the README at the root, and "/docs/a.png" too, as GitHub
// reads it. Images inside code are not images and are left alone, and so are
// links: only an image makes the build fail.
func absolutizeImages(src, owner, repo, tag string) string {
	b := []byte(src)
	base := rawContentBase + owner + "/" + repo + "/" + tag + "/"
	doc := commonMarkParser.Parse(text.NewReader(b))
	var edits []edit
	seen := map[int]bool{}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		dest := img.Destination
		if !isRepoRelative(string(dest)) {
			return ast.WalkContinue, nil
		}
		// The destination is a slice of b when it was written without escapes
		// or entities, in the image itself or in a reference definition. Its
		// offset is then the difference in capacity. A destination the parser
		// had to unescape is a copy; it is left as written.
		start := cap(b) - cap(dest)
		stop := start + len(dest)
		if len(dest) == 0 || start < 0 || stop > len(b) || &b[start] != &dest[0] || seen[start] {
			return ast.WalkContinue, nil
		}
		seen[start] = true // a reference definition can serve several images
		edits = append(edits, edit{start, stop, base + strings.TrimLeft(strings.TrimPrefix(string(dest), "./"), "/")})
		return ast.WalkContinue, nil
	})
	if len(edits) == 0 {
		return src
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out strings.Builder
	last := 0
	for _, e := range edits {
		out.Write(b[last:e.start])
		out.WriteString(e.repl)
		last = e.stop
	}
	out.Write(b[last:])
	return out.String()
}

// isRepoRelative reports whether an image destination names a file in the
// connector's repository rather than a URL or an anchor.
func isRepoRelative(dest string) bool {
	switch {
	case dest == "",
		strings.HasPrefix(dest, "#"),
		strings.HasPrefix(dest, "//"),
		uriScheme.MatchString(dest):
		return false
	}
	return true
}

// absolutizeDescriptionImages applies absolutizeImages to the description of
// one release's connector.yaml, in place.
func absolutizeDescriptionImages(specs map[string]any, owner, repo, tag string) {
	spec, ok := specs["specification"].(map[string]any)
	if !ok {
		return
	}
	if d, ok := spec["description"].(string); ok {
		spec["description"] = absolutizeImages(d, owner, repo, tag)
	}
}
