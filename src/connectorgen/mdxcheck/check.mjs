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

// Compiles generated connector pages, and escaped connector Markdown, with the
// site's own Docusaurus MDX pipeline: the docusaurus.config.ts of the site, the
// @docusaurus/mdx-loader preprocessor, front matter parser and remark plugins,
// and the @mdx-js/mdx version they resolve. Run by TestPagesCompileWithDocusaurus
// in ../mdx_test.go; it reads a manifest the test writes.
//
// For a page it checks that the page compiles, that its front matter parses to
// the expected title and description, and that the author and asset names render
// as the text they are.
//
// For a fragment (one escaped description) it checks that the escaped text
// compiles, that it contains no JSX, expression or ESM node, and that it reads
// the same as the original parsed as CommonMark + GFM: the same code spans and
// code blocks with the same content, and the same text. HTML comments are
// removed from the original first, because a renderer hides them.
//
// Exit status 1 and one line per failure when anything does not hold.

import {createRequire} from 'node:module';
import {readFile} from 'node:fs/promises';
import path from 'node:path';
import {pathToFileURL} from 'node:url';

const [manifestPath] = process.argv.slice(2);
if (!manifestPath) {
  console.error('usage: node check.mjs <manifest.json>');
  process.exit(2);
}
const manifest = JSON.parse(await readFile(manifestPath, 'utf8'));
const siteDir = path.resolve(manifest.siteDir);

const siteRequire = createRequire(path.join(siteDir, 'package.json'));
const {loadSiteConfig} = siteRequire('@docusaurus/core/lib/server/config.js');
const {compileToJSX} = siteRequire('@docusaurus/mdx-loader/lib/utils.js');
const {DEFAULT_PARSE_FRONT_MATTER} = siteRequire('@docusaurus/utils');

// Resolve the reference parser's packages from mdx-loader's own location, so
// both sides use the versions Docusaurus uses.
const loaderRequire = createRequire(siteRequire.resolve('@docusaurus/mdx-loader'));
const esm = (name) => import(pathToFileURL(loaderRequire.resolve(name)).href);
const {createProcessor} = await esm('@mdx-js/mdx');
const {default: remarkGfm} = await esm('remark-gfm');
const {default: remarkDirective} = await esm('remark-directive');

const {siteConfig} = await loadSiteConfig({siteDir});

// Runs before every other transform, so it sees the tree as parsed.
let captured;
function capture() {
  return (tree) => {
    captured = structuredClone(tree);
  };
}

// The options the docs plugin passes to mdx-loader, for this site.
const options = {
  markdownConfig: siteConfig.markdown,
  admonitions: true,
  remarkPlugins: [],
  rehypePlugins: [],
  recmaPlugins: [],
  beforeDefaultRemarkPlugins: [capture],
  beforeDefaultRehypePlugins: [],
  staticDirs: siteConfig.staticDirectories.map((d) => path.resolve(siteDir, d)),
  siteDir,
};

// MDX has no indented code; the reference must not have it either, or a
// four-space line would count as code on one side only.
function disableIndentedCode() {
  const data = this.data();
  (data.micromarkExtensions ||= []).push({disable: {null: ['codeIndented']}});
}
const reference = createProcessor({
  format: 'md',
  remarkPlugins: [remarkGfm, remarkDirective, disableIndentedCode],
});

const failures = [];
const fail = (where, msg) => failures.push(`${where}: ${msg}`);

const listDir = path.join(siteDir, 'docs/1-using/5-connectors/10-list');

async function compile(name, fileContent) {
  const filePath = path.join(listDir, name);
  const {frontMatter} = await siteConfig.markdown.parseFrontMatter({
    filePath,
    fileContent,
    defaultParseFrontMatter: DEFAULT_PARSE_FRONT_MATTER,
  });
  captured = undefined;
  await compileToJSX({fileContent, filePath, frontMatter, options, compilerName: 'server'});
  return {frontMatter, tree: captured};
}

const MDX_NODES = new Set([
  'mdxJsxFlowElement',
  'mdxJsxTextElement',
  'mdxFlowExpression',
  'mdxTextExpression',
  'mdxjsEsm',
]);
const BLOCKS = new Set([
  'paragraph', 'heading', 'code', 'listItem', 'blockquote', 'thematicBreak',
  'table', 'tableRow', 'tableCell', 'containerDirective', 'leafDirective',
]);

function walk(node, fn) {
  fn(node);
  for (const child of node.children ?? []) walk(child, fn);
}

function textOf(node) {
  let out;
  if (node.type === 'textDirective' || node.type === 'leafDirective' || node.type === 'containerDirective') {
    const label = (node.children ?? []).map(textOf).join('');
    out = `:${node.name}${label ? `[${label}]` : ''}`;
  } else if (typeof node.value === 'string') {
    out = node.value;
  } else {
    out = (node.children ?? []).map(textOf).join('');
  }
  return BLOCKS.has(node.type) ? `${out}\n` : out;
}

const squash = (s) => s.replace(/\s+/g, ' ').trim();

// firstDifference describes where two arrays or strings first differ, so a
// failure on a long description stays readable.
function firstDifference(got, want) {
  let i = 0;
  while (i < got.length && i < want.length && got[i] === want[i]) i++;
  if (typeof got === 'string') {
    const from = Math.max(0, i - 40);
    return `at character ${i}:\n    got  ${JSON.stringify(got.slice(from, i + 80))}\n    want ${JSON.stringify(want.slice(from, i + 80))}`;
  }
  return `at item ${i} of ${got.length} (want ${want.length}):\n    got  ${JSON.stringify(got[i])}\n    want ${JSON.stringify(want[i])}`;
}

function codeOf(tree) {
  const out = [];
  walk(tree, (n) => {
    // mdast keeps a line break inside a code span; HTML renders it as a space
    // (mdast-util-to-hast), and the escaper writes it as one.
    if (n.type === 'inlineCode') out.push(`inlineCode:${n.value.replace(/\r?\n|\r/g, ' ')}`);
    if (n.type === 'code') out.push(`code:${n.value}`);
  });
  return out;
}

function findSpan(tree, prefix) {
  let found;
  walk(tree, (n) => {
    if (!found && n.type.startsWith('mdxJsx') && n.name === 'span') {
      const t = textOf(n);
      if (t.startsWith(prefix)) found = t;
    }
  });
  return found;
}

for (const page of manifest.pages ?? []) {
  const where = path.basename(page.file);
  let result;
  try {
    result = await compile(where, await readFile(page.file, 'utf8'));
  } catch (err) {
    fail(where, `does not compile: ${err.message.split('\n').slice(0, 3).join(' | ')}`);
    continue;
  }
  const {frontMatter, tree} = result;
  const want = page.expect ?? {};
  for (const key of ['title', 'description']) {
    if (typeof frontMatter[key] !== 'string') {
      fail(where, `front matter ${key} is ${JSON.stringify(frontMatter[key])}, want a string`);
    } else if (key in want && frontMatter[key] !== want[key]) {
      fail(where, `front matter ${key} is ${JSON.stringify(frontMatter[key])}, want ${JSON.stringify(want[key])}`);
    }
  }
  if ('author' in want) {
    const got = findSpan(tree, 'Author: ');
    const exp = `Author: ${want.author}`;
    if (got !== exp) fail(where, `author renders as ${JSON.stringify(got)}, want ${JSON.stringify(exp)}`);
  }
  if (want.assets) {
    const links = [];
    walk(tree, (n) => {
      if (n.type === 'link' && n.url.includes('/releases/download/')) links.push(textOf(n));
    });
    if (JSON.stringify(links) !== JSON.stringify(want.assets)) {
      fail(where, `asset links read ${JSON.stringify(links)}, want ${JSON.stringify(want.assets)}`);
    }
  }
}

for (const frag of manifest.fragments ?? []) {
  const where = `fragment ${JSON.stringify(frag.name)}`;
  let tree;
  try {
    ({tree} = await compile('fragment.mdx', frag.output));
  } catch (err) {
    fail(where, `does not compile: ${err.message.split('\n').slice(0, 3).join(' | ')}`);
    continue;
  }
  walk(tree, (n) => {
    if (MDX_NODES.has(n.type)) fail(where, `escaped text contains a ${n.type} node`);
  });

  const ref = reference.parse(frag.input);
  walk(ref, (n) => {
    if (n.type === 'html' && n.value.startsWith('<!--')) n.value = '';
  });
  const gotCode = codeOf(tree);
  const wantCode = codeOf(ref);
  if (JSON.stringify(gotCode) !== JSON.stringify(wantCode)) {
    fail(where, `code differs ${firstDifference(gotCode, wantCode)}`);
  }
  if (frag.checkText !== false) {
    const got = squash(textOf(tree));
    const want = squash(textOf(ref));
    if (got !== want) fail(where, `text differs ${firstDifference(got, want)}`);
  }
}

const checked = `${(manifest.pages ?? []).length} pages, ${(manifest.fragments ?? []).length} fragments`;
if (failures.length > 0) {
  console.log(failures.join('\n'));
  console.log(`${failures.length} failures (${checked})`);
  process.exit(1);
}
console.log(`ok: ${checked}`);
