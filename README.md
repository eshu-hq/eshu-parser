# eshu-parser

Standalone CGO tree-sitter and structured-file parsing engine for [Eshu](https://github.com/eshu-hq/eshu).

`eshu-parser` extracts deterministic code symbols, call graphs, dead-code roots, dataflow evidence, infrastructure resources, and dependency manifests from repositories without depending on Eshu core.

## Architecture

```mermaid
flowchart LR
    Parser["eshu-parser<br/>(CGO tree-sitter + IaC/config parsers)"]
    SDK["eshu-sdk/parsercontract<br/>(shared pure-Go contracts)"]
    Collector["eshu-collector-git<br/>(repository fact collector)"]
    Core["eshu<br/>(pure-Go context graph core)"]

    Parser --> SDK
    Collector --> Parser
    Collector --> SDK
    Collector -->|fact envelopes| Core
```

`eshu-parser` depends only on the Go standard library, tree-sitter grammar bindings, structured-format and protobuf parsers (HCL, YAML, TOML, SCIP), `golang.org/x/mod`, and `github.com/eshu-hq/eshu-sdk` modules. Imports back to Eshu core (`github.com/eshu-hq/eshu`) are blocked in CI by `TestNoCoreModuleImports`.

## Supported Languages and Formats

| Family | Languages / Formats | Engine |
| --- | --- | --- |
| Systems | C (`v0.24.2`), C++ (`v0.23.4`), Go (`v0.25.0`), Rust (`v0.24.2`), Swift (`v1.9.5`), Dart (`a9bdfa3`), C# (`v0.25.1`) | Tree-sitter (`go-tree-sitter v0.25.0`) |
| JVM | Java (`v0.23.5`), Kotlin (`v1.1.0`), Scala (`v0.26.15`), Groovy (`v0.9.0`), Gradle, Maven, sbt | Tree-sitter + structured parsers |
| Scripting & Web | JavaScript / JSX (`v0.25.0`), TypeScript / TSX (`v0.23.2`), Python (`v0.25.0`), Ruby (`v0.23.1`), PHP (`v0.26.0`), Elixir (`v0.3.5-eshu.1`), Perl (`v1.9.9`), Haskell (`v0.24.1`) | Tree-sitter |
| Data & Queries | SQL (`v1.9.13`), dbt SQL, SCIP (`v0.10.0`) | Tree-sitter + protobuf |
| Infrastructure & Config | Terraform / Terragrunt (`hcl/v2 v2.26.0`), Packer, YAML (`yaml.v3`), Kubernetes / Helm / Flux / Kustomize / Argo CD / Crossplane / Ansible, CloudFormation, Dockerfile, JSON, deploy configs, PHP/INI configs | Structured parsers |
| Dependency Manifests & Lockfiles | `go.mod`, `Cargo.toml`/`Cargo.lock`, `package.json`/`package-lock.json`/`yarn.lock`/`pnpm-lock.yaml`, `requirements.txt`/`constraints.txt`/`pyproject.toml`/`Pipfile`/`Pipfile.lock`/`poetry.lock`/`uv.lock`, `pom.xml`, `build.gradle*`/`libs.versions.toml`, `build.sbt`, `composer.json`/`composer.lock`, `Gemfile`/`Gemfile.lock`, `*.csproj`/`Directory.Packages.props`/`packages.lock.json`, `Package.resolved`, `mix.lock`, `pubspec.*`, `*.cabal`, `.npmrc` | Dedicated manifest/lockfile parsers |

## Usage

```go
package main

import (
	"fmt"
	"log"

	parser "github.com/eshu-hq/eshu-parser"
)

func main() {
	engine, err := parser.DefaultEngine()
	if err != nil {
		log.Fatal(err)
	}
	payload, err := engine.ParsePath("/path/to/repo", "/path/to/repo/main.go", false, parser.Options{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(payload["lang"])
}
```

### Admission Table CLI

`cmd/parser-admission-doc` renders and verifies the parser file-admission matrix against [docs/public/languages/admitted-files.md](docs/public/languages/admitted-files.md):

```bash
CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17" go run ./cmd/parser-admission-doc -repo-root . -check
```

## Build and Test

Go 1.26+ (`go.mod`), CGO, and a C17 toolchain (`gcc` or `clang`) are required to compile the tree-sitter C grammars:

```bash
make build      # compile all packages
make test       # run unit and package tests
make race       # run tests with the Go race detector
make lint       # run golangci-lint and formatting checks
make boundary   # verify core-import, 500-line file cap, and 40-file directory cap guards
make pre-push   # run full local CI parity (vet, lint, tidy-check, caps, boundary, build, test)
```

Or invoke Go directly:

```bash
CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17" go build ./...
CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17" go vet ./...
CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17" go test -race -count=1 ./...
```

## Documentation and License

- Platform documentation and architecture: [github.com/eshu-hq/eshu](https://github.com/eshu-hq/eshu)
- Telemetry and diagnostic logging: [docs/reference/telemetry.md](docs/reference/telemetry.md)
- Admitted file matrix: [docs/public/languages/admitted-files.md](docs/public/languages/admitted-files.md)
- License: [MIT](LICENSE)
