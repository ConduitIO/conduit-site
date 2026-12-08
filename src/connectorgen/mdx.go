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
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// This file turns text written by connector authors (connector.yaml) into text
// that is safe to put in an MDX page. A connector's description, summary,
// author and release asset names come from other repositories and land on
// conduitdata.io through a workflow that merges its own pull request, so
// anything here that MDX cannot compile breaks every build of the site (#404).
//
// MDX 3 is CommonMark with HTML, autolinks and indented code removed, and JSX
// ("<"), expressions ("{") and ESM ("import"/"export" at the start of a line)
// added. The escaper neutralises the added constructs everywhere except inside
// code, where MDX does not parse them. TestPagesCompileWithDocusaurus checks
// the output with the site's own MDX pipeline.

// escapeMDXText makes connector Markdown safe to embed in an MDX page.
//
// Outside code spans and fenced code blocks:
//   - HTML comments are removed, as a Markdown renderer would hide them;
//   - autolinks (<https://x>, <a@b.c>) become Markdown links;
//   - every other "<", and every "{" and "}", is written as a character
//     reference, so HTML tags show as the text they are;
//   - "import" or "export" at the start of a line gets its first letter
//     written as a character reference, so MDX does not read it as ESM.
//
// Code is found by parsing with a CommonMark parser configured the way MDX
// parses, so code spans that cross lines, backtick runs of any length and
// fences of either kind and any length are handled as MDX will see them.
// Backslash escapes ("\<", "\{") are already literal and are left alone.
func escapeMDXText(v any) string {
	src := []byte(asString(v))
	src = rewriteHTMLConstructs(src)
	prot, joins := protectedCode(src)

	var b strings.Builder
	b.Grow(len(src) + len(src)/8)
	lineStart := true
	for i := 0; i < len(src); i++ {
		c := src[i]
		if stop, ok := joins[i]; ok {
			b.WriteByte(' ')
			i = stop - 1
			lineStart = false
			continue
		}
		if prot[i] {
			b.WriteByte(c)
			lineStart = c == '\n'
			continue
		}
		if lineStart {
			if r, ok := esmKeywordAt(src, prot, i); ok {
				fmt.Fprintf(&b, "&#%d;", r)
				lineStart = false
				continue
			}
		}
		switch {
		case c == '\\' && i+1 < len(src) && !prot[i+1] && isASCIIPunct(src[i+1]):
			// A backslash escape is already literal in both CommonMark and MDX.
			b.WriteByte(c)
			b.WriteByte(src[i+1])
			i++
		case c == '<':
			b.WriteString("&lt;")
		case c == '{':
			b.WriteString("&#123;")
		case c == '}':
			b.WriteString("&#125;")
		default:
			b.WriteByte(c)
		}
		// Indentation keeps us at the start of the line: MDX reads ESM only
		// without indentation, but escaping an indented keyword costs nothing.
		lineStart = c == '\n' || (lineStart && (c == ' ' || c == '\t'))
	}
	return mdxCodeBlockFence.ReplaceAllString(b.String(), "$1 $2")
}

// mdxCodeBlockFence matches the fences Docusaurus unwraps before MDX sees the
// page (unwrapMdxCodeBlocks in @docusaurus/utils), which would turn the block's
// content into live MDX. Its pattern needs "mdx-code-block" right before the
// line break, so a trailing space, which CommonMark strips from an info string,
// leaves the block as code.
var mdxCodeBlockFence = regexp.MustCompile("(?m)^( *````? *mdx-code-block)(\r?)$")

// esmKeywordAt reports whether src[i:] starts with "import" or "export" as a
// whole word, and returns the code point of its first letter.
func esmKeywordAt(src []byte, prot []bool, i int) (byte, bool) {
	for _, kw := range []string{"import", "export"} {
		end := i + len(kw)
		if end > len(src) || string(src[i:end]) != kw || prot[end-1] {
			continue
		}
		if end < len(src) && isIdentByte(src[end]) {
			continue
		}
		return kw[0], true
	}
	return 0, false
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

func isASCIIAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// commonMarkParser parses the way CommonMark does, minus indented code, which
// MDX does not have. It still knows raw HTML and autolinks, so that comments and
// autolinks are found with CommonMark's precedence against code spans.
var commonMarkParser = newParser(true)

// mdxParser parses the way MDX parses text whose "<" has been escaped: no
// indented code, no HTML, no autolinks. GFM tables are on because Docusaurus
// enables remark-gfm, and a "|" ends a table cell even inside backticks.
var mdxParser = newParser(false)

func newParser(html bool) parser.Parser {
	indented := reflect.TypeOf(parser.NewCodeBlockParser())
	htmlBlock := reflect.TypeOf(parser.NewHTMLBlockParser())
	var blocks []util.PrioritizedValue
	for _, p := range parser.DefaultBlockParsers() {
		t := reflect.TypeOf(p.Value)
		if t == indented || t == htmlBlock {
			continue
		}
		blocks = append(blocks, p)
	}
	autoLink := reflect.TypeOf(parser.NewAutoLinkParser())
	rawHTML := reflect.TypeOf(parser.NewRawHTMLParser())
	var inlines []util.PrioritizedValue
	for _, p := range parser.DefaultInlineParsers() {
		t := reflect.TypeOf(p.Value)
		if !html && (t == autoLink || t == rawHTML) {
			continue
		}
		inlines = append(inlines, p)
	}
	p := parser.NewParser(
		parser.WithBlockParsers(blocks...),
		parser.WithInlineParsers(inlines...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
	)
	md := goldmark.New(goldmark.WithParser(p), goldmark.WithExtensions(extension.Table))
	return md.Parser()
}

type edit struct {
	start, stop int
	repl        string
}

// rewriteHTMLConstructs removes HTML comments and turns autolinks into
// Markdown links. Neither exists in MDX: a comment or an autolink left in place
// is parsed as a JSX tag and fails to compile.
func rewriteHTMLConstructs(src []byte) []byte {
	doc := commonMarkParser.Parse(text.NewReader(src))
	var edits []edit
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.RawHTML:
			if n.Segments.Len() == 0 {
				break
			}
			start, stop := n.Segments.At(0).Start, n.Segments.At(n.Segments.Len()-1).Stop
			if strings.HasPrefix(string(src[start:stop]), "<!--") {
				edits = append(edits, edit{start, stop, ""})
			}
		case *ast.AutoLink:
			label := n.Label(src)
			// Label returns a slice of src, so its offset is the difference in
			// capacity. The checks below confirm it is the <...> form and not a
			// GFM literal (not enabled here, but the check costs nothing).
			start := cap(src) - cap(label)
			stop := start + len(label)
			if start < 1 || stop >= len(src) || src[start-1] != '<' || src[stop] != '>' {
				break
			}
			dest := string(n.URL(src))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(dest), "mailto:") {
				dest = "mailto:" + dest
			}
			edits = append(edits, edit{start - 1, stop + 1,
				"[" + escapeMDXInline(string(label)) + "](" + escapeLinkDestination(dest) + ")"})
		}
		return ast.WalkContinue, nil
	})
	if len(edits) == 0 {
		return src
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out []byte
	last := 0
	for _, e := range edits {
		if e.start < last { // overlapping nodes cannot happen; be safe anyway
			continue
		}
		out = append(out, src[last:e.start]...)
		out = append(out, e.repl...)
		last = e.stop
	}
	return append(out, src[last:]...)
}

// protectedCode marks the bytes of src that MDX will read as code: the content
// of code spans and the info string and lines of fenced code blocks.
//
// It also returns, keyed by start, the line breaks inside code spans (with the
// container prefix or indentation that follows them), to be written as a single
// space. CommonMark renders a line break in a code span as a space, so this
// changes nothing on the page, but MDX checks every line for the start of a JSX
// tag or an expression before it continues a paragraph, so a code span line
// that starts with "<" or "{" does not compile.
func protectedCode(src []byte) ([]bool, map[int]int) {
	prot := make([]bool, len(src))
	joins := map[int]int{}
	mark := func(start, stop int) {
		for i := start; i < stop && i < len(prot); i++ {
			prot[i] = true
		}
	}
	doc := mdxParser.Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.CodeSpan:
			// The children are the span's text, one segment per line.
			var segs []text.Segment
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					segs = append(segs, t.Segment)
				}
			}
			for i, seg := range segs {
				mark(seg.Start, seg.Stop)
				if i == 0 {
					continue
				}
				gap := segs[i-1].Stop
				for gap > segs[i-1].Start && (src[gap-1] == '\n' || src[gap-1] == '\r') {
					gap--
				}
				if gap < seg.Start && strings.ContainsAny(string(src[gap:seg.Start]), "\r\n") {
					joins[gap] = seg.Start
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock:
			if n.Info != nil {
				mark(n.Info.Segment.Start, n.Info.Segment.Stop)
			}
			lines := n.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				mark(seg.Start, seg.Stop)
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return prot, joins
}

// escapeMDXInline makes a short plain-text value (an author, a connector name,
// an asset file name) render literally in Markdown and MDX inline content,
// including inside a JSX element's children and a link's label. Every
// character Markdown, GFM or MDX could read as syntax is backslash-escaped;
// an underscore between two letters or digits is left alone because it can
// neither open nor close emphasis. Line breaks become spaces, because a value
// that is one line in the template must stay one line.
func escapeMDXInline(v any) string {
	s := strings.ToValidUTF8(asString(v), "�")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\r' || c == '\n' || c == '\t':
			b.WriteByte(' ')
		case c == '_':
			if i > 0 && i+1 < len(s) && isASCIIAlnum(s[i-1]) && isASCIIAlnum(s[i+1]) {
				b.WriteByte(c)
			} else {
				b.WriteString(`\_`)
			}
		case strings.IndexByte("\\`*[]<>{}&~|#!", c) >= 0:
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// escapeLinkDestination percent-encodes the characters that would end or break
// a Markdown link destination. The result names the same URL.
func escapeLinkDestination(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c == 0x7f || strings.IndexByte(`()<>\{}`+"`", c) >= 0 {
			fmt.Fprintf(&b, "%%%02X", c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// yamlString returns s as a YAML double-quoted scalar, for front matter.
// Characters YAML does not allow in a document are written as \u escapes.
func yamlString(v any) string {
	s := asString(v)
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case yamlPrintable(r):
			b.WriteRune(r)
		case r > 0xFFFF:
			fmt.Fprintf(&b, `\U%08X`, r)
		default:
			fmt.Fprintf(&b, `\u%04X`, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// yamlPrintable is YAML 1.2's c-printable, minus the BOM.
func yamlPrintable(r rune) bool {
	switch {
	case r == utf8.RuneError:
		return false // invalid UTF-8 in the input; escaped as U+FFFD
	case r >= 0x20 && r <= 0x7E, r == 0x85:
		return true
	case r >= 0xA0 && r <= 0xD7FF:
		return true
	case r >= 0xE000 && r <= 0xFFFD:
		return r != 0xFEFF
	case r >= 0x10000 && r <= 0x10FFFF:
		return true
	}
	return false
}

// asString turns a value read from connector.yaml into a string. A missing
// field is nil and renders as empty, not as "<no value>".
func asString(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}
