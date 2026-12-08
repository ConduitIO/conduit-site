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

import "strings"

// escapeMDXText makes upstream connector prose safe to embed in an MDX page.
// MDX parses every "<" in prose as the start of a JSX tag, so text such as
// "L <= size <= E" in a connector description fails the whole site build.
// A "<" that cannot start a tag (not followed by a letter, "/" or "!") is
// written as "&lt;". Text inside inline code spans and fenced code blocks is
// left alone, because MDX does not parse JSX there.
func escapeMDXText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inFence := false
	lines := strings.SplitAfter(s, "\n")
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			b.WriteString(line)
			continue
		}
		if inFence {
			b.WriteString(line)
			continue
		}
		inCode := false
		for i := 0; i < len(line); i++ {
			c := line[i]
			switch {
			case c == '`':
				inCode = !inCode
				b.WriteByte(c)
			case c == '<' && !inCode && !startsTag(line[i+1:]):
				b.WriteString("&lt;")
			default:
				b.WriteByte(c)
			}
		}
	}
	return b.String()
}

func startsTag(rest string) bool {
	if rest == "" {
		return false
	}
	c := rest[0]
	return c == '/' || c == '!' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
