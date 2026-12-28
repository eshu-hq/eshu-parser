# Contributing to eshu-parser

Thank you for contributing to `eshu-parser`.

## Local checks

This module uses Go `1.26.12` and CGO (`CGO_CFLAGS="-O2 -g -std=gnu17"` for
tree-sitter C grammars). Before opening a pull request, run:

```bash
make pre-push
```

When changing parser registry definitions, regenerate and verify the admitted
file matrix:

```bash
CGO_ENABLED=1 CGO_CFLAGS="-O2 -g -std=gnu17" go run ./cmd/parser-admission-doc -repo-root . -check
```

## Boundaries and code hygiene

- Do not import core `eshu` packages (`TestNoCoreModuleImports` enforces this).
- Keep Go files at or under 500 lines and include
  `SPDX-License-Identifier: MIT` at the top of every source file.
- Package contracts live in each package's `doc.go`. Update it when behavior
  changes.

## Pull requests

Keep pull requests focused, explain the parser or registry change and the
verification commands run, and make sure CI passes.
