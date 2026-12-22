# ConnectorGen

This is a simple tool to generate the list of Conduit connectors that can be
found on GitHub. It works by fetching all dependents of the Conduit Connector
SDK and then adding information about the connector (found in the repository),
the available releases, etc.

The repositories are sorted by URL, making it possible to more easily review the
changes.

# Usage

## GitHub workflow

A GitHub workflow that automatically generates the list once a week and opens a
pull request with the changes is defined
in [update-connectors-list.yaml](/.github/workflows/update-connectors-list.yaml).
It merges that pull request itself, but only after `go test ./...` here and
`yarn build` of the whole site pass; otherwise it leaves the pull request open
and the run fails.

## Manual

Assuming that [gh](https://cli.github.com/) is installed, `connectorgen` can be invoked in the following
way:

```shell
GITHUB_TOKEN=$(gh auth token) make generate 
```

# Hand-written notes

`make generate` deletes every page in the connector list directory and writes
them again, so never edit a generated page. To add hand-written content to a
connector's page, put MDX in `notes/<connector name>.mdx` (the name in the
connector's `connector.yaml`, for example `notes/postgres.mdx`). It is rendered
above "Latest release". The notes are not versioned with the connector, so
review them when the connector's behaviour changes.

# Escaping and the MDX check

Connector metadata is written by other repositories, so everything taken from
`connector.yaml` passes through an escaper in `mdx.go` before it lands on a
page: the description keeps its Markdown and code, the other fields render as
literal text. `TestPagesCompileWithDocusaurus` generates every page from the
committed data, plus pages for made-up connectors with hostile metadata, and
compiles them and every description with the site's own Docusaurus MDX pipeline
(`mdxcheck/check.mjs`). It also checks that each escaped description has the
same code and text as the original read as CommonMark. It needs the site's
dependencies:

```shell
(cd ../.. && yarn install --frozen-lockfile)
GOWORK=off go test ./...
```

An image in a description that points into the connector's repository
(`![x](docs/app.png)`, as in a README) would resolve against the generated page,
and Docusaurus fails the build when the file is not there. `images.go` rewrites
such an image to the file on `raw.githubusercontent.com` at the release's tag
before the description is escaped. The path is joined to the directory of
`connector.yaml` (the repository root) with `path.Join`, so `./` and `../`
resolve; a path that climbs above the root is left as written. Links are left
alone.

Without `node_modules` the test skips; CI sets `CONNECTORGEN_REQUIRE_MDX=1` so
that it cannot. When a description breaks the site build, add it to
`adversarialDescriptions` in `mdx_test.go`.

# Future work

* Automatically approve the PR (if the changes are safe)
