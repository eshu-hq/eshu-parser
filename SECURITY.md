# Security Policy

## Supported Versions

Security fixes target the latest tagged release and `main`.

| Version | Supported |
| ------- | --------- |
| Latest  | Yes       |
| Older   | No        |

## Reporting a Vulnerability

Do not open a public GitHub issue for security problems.

1. Use [GitHub private vulnerability reporting](https://github.com/eshu-hq/eshu-parser/security/advisories/new) or follow the [organization security policy](https://github.com/eshu-hq/.github/blob/main/SECURITY.md).
2. Include impact, reproduction steps, affected parsers or inputs, and any suggested mitigation.

## Parser Safety

- `eshu-parser` parses untrusted repository files in memory with bounded file
  read caps and content-store redaction policies.
- If you discover a panic, unbounded allocation, or redaction bypass on a
  crafted input, report it privately with a minimal reproducing file.
