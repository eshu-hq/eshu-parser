// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package configmgmt extracts structured configuration-management dependency
// declarations from r10k Puppetfile and Berkshelf Berksfile manifests without
// depending on the parent parser package.
//
// ParsePuppetfile reads a Puppetfile and emits deterministic puppet_modules
// rows capturing each `mod` declaration's name, 1-based line number, source
// kind ("git" or "forge"), git URL, version pin, and git ref/tag/branch/commit
// options. ParseBerksfile reads a Berksfile and emits deterministic
// chef_cookbooks rows capturing each `cookbook` declaration's name, 1-based
// line number, source kind ("git", "github", "path", or "supermarket"), git
// URL, GitHub slug, local path, relative subdirectory, version constraint, and
// ref/tag/branch options. Both parsers strip Ruby `#` comments with quote
// awareness and scope options strictly to each declaration so options never
// bleed across adjacent entries.
package configmgmt
