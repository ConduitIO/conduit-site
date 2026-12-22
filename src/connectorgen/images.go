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
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// rawContentBase is where GitHub serves a repository's files at a tag.
const rawContentBase = "https://raw.githubusercontent.com/"

// descriptionDir is the directory, relative to the repository root, of the file
// a description is read from: connector.yaml, which sits at the root. A relative
// image path resolves against it, as GitHub resolves it in that file.
const descriptionDir = ""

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
// rewritten when it has no URI scheme and does not start with "#" or "//".
// A relative path is joined to descriptionDir with path.Join, so "./" and
// "../" segments are resolved; "/docs/a.png" resolves against the repository
// root, as GitHub reads it. A relative path that climbs above the repository
// root names no file in it, so it is left as written rather than pointed at
// some other file: the build then fails on it, which is the signal to fix the
// description. Images inside code are not images and are left alone, and so
// are links: only an image makes the build fail.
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
		file, ok := repoPath(string(dest))
		if !ok {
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
		edits = append(edits, edit{start, stop, base + file})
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

// repoPath resolves an image destination to a path inside the repository,
// without a leading slash. It reports false when the destination climbs above
// the repository root or names the root itself.
func repoPath(dest string) (string, bool) {
	var p string
	if strings.HasPrefix(dest, "/") {
		// Rooted: path.Clean cannot climb above "/", so it stays in the repository.
		p = strings.TrimPrefix(path.Clean(dest), "/")
	} else {
		p = path.Join(descriptionDir, dest)
		if p == ".." || strings.HasPrefix(p, "../") {
			return "", false
		}
	}
	if p == "" || p == "." {
		return "", false
	}
	return p, true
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
