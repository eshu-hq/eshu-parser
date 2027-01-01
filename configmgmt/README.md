# `configmgmt`

Structured parsers for Ruby-DSL configuration management manifests:

- `Puppetfile` (r10k): `ParsePuppetfile` emits `puppet_modules` rows with
  `name`, `line_number`, `source_kind` (`git` or `forge`), `git_source`,
  `version`, `ref`, `tag`, `branch`, `commit`, `path`, and `lang`.
- `Berksfile` (Berkshelf): `ParseBerksfile` emits `chef_cookbooks` rows with
  `name`, `line_number`, `source_kind` (`git`, `github`, `path`, or
  `supermarket`), `git_source`, `github`, `local_path`, `rel`, `version`,
  `ref`, `tag`, `branch`, `path`, and `lang`.

## Parsing invariants

- Comments starting with `#` outside single- or double-quoted strings are
  stripped without altering line numbers; `#` characters inside quoted URLs or
  fragments are preserved.
- Each parser flushes an open declaration only on its own top-level
  directives (`mod`, `forge`, `moduledir` in `ExtractPuppetModules`;
  `cookbook`, `source`, `metadata`, `group`, `end`, `solver` in
  `ExtractChefCookbooks`). Blank lines do not end a declaration, so
  blank-separated option lines stay attached to the active entry.
- Emitted buckets are sorted deterministically by `line_number` and `name`.
