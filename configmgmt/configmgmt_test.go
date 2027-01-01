// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package configmgmt

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
)

func TestParsePuppetfileScopingCommentsAndSources(t *testing.T) {
	t.Parallel()

	content := `# r10k Puppetfile
forge 'https://forge.puppet.com'

# Forge-only module placed before a git-backed module: must NOT absorb :git.
mod 'puppetlabs-stdlib', '9.4.0'

# Commented-out module must be ignored:
# mod 'commented-out', :git => 'https://github.com/acme/commented'

mod 'acme-base',
  :git => 'https://github.com/acme/deployable-source', # inline comment
  :ref => 'v1.0.0'

mod 'acme-net',
  git: 'https://github.com/acme/net#v2',
  branch: 'main',
  commit: 'abcdef123456'

mod 'acme-tagged', :git => 'https://github.com/acme/tagged.git', :tag => 'v3.2.1'
`

	dir := t.TempDir()
	path := filepath.Join(dir, "Puppetfile")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	got, err := ParsePuppetfile(path, false, shared.Options{})
	if err != nil {
		t.Fatalf("ParsePuppetfile() error = %v", err)
	}
	if got["lang"] != "puppetfile" {
		t.Fatalf("lang = %#v, want puppetfile", got["lang"])
	}
	rows, ok := got["puppet_modules"].([]map[string]any)
	if !ok {
		t.Fatalf("puppet_modules = %T, want []map[string]any", got["puppet_modules"])
	}
	if len(rows) != 4 {
		t.Fatalf("len(puppet_modules) = %d, want 4: %#v", len(rows), rows)
	}

	// Row 0: forge-only module (no git bleed)
	if rows[0]["name"] != "puppetlabs-stdlib" || rows[0]["source_kind"] != "forge" || rows[0]["git_source"] != "" || rows[0]["version"] != "9.4.0" || rows[0]["line_number"] != 5 {
		t.Errorf("row[0] = %#v, want forge puppetlabs-stdlib at line 5", rows[0])
	}
	// Row 1: rocket syntax with inline comment
	if rows[1]["name"] != "acme-base" || rows[1]["source_kind"] != "git" || rows[1]["git_source"] != "https://github.com/acme/deployable-source" || rows[1]["ref"] != "v1.0.0" || rows[1]["line_number"] != 10 {
		t.Errorf("row[1] = %#v, want git acme-base at line 10", rows[1])
	}
	// Row 2: Ruby 1.9 keyword syntax with # inside quoted URL preserved
	if rows[2]["name"] != "acme-net" || rows[2]["git_source"] != "https://github.com/acme/net#v2" || rows[2]["branch"] != "main" || rows[2]["commit"] != "abcdef123456" || rows[2]["line_number"] != 14 {
		t.Errorf("row[2] = %#v, want git acme-net at line 14", rows[2])
	}
	// Row 3: single-line tag
	if rows[3]["name"] != "acme-tagged" || rows[3]["git_source"] != "https://github.com/acme/tagged.git" || rows[3]["tag"] != "v3.2.1" || rows[3]["line_number"] != 19 {
		t.Errorf("row[3] = %#v, want git acme-tagged at line 19", rows[3])
	}

	// Determinism check
	again, err := ParsePuppetfile(path, false, shared.Options{})
	if err != nil {
		t.Fatalf("second ParsePuppetfile() error = %v", err)
	}
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("ParsePuppetfile is non-deterministic:\nfirst:  %#v\nsecond: %#v", got, again)
	}
}

func TestParseBerksfileScopingCommentsAndSources(t *testing.T) {
	t.Parallel()

	content := `# Berkshelf Berksfile
source 'https://supermarket.chef.io'

# Supermarket-only cookbook must NOT absorb git: from next cookbook.
cookbook 'nginx', '~> 12.0'

# cookbook 'commented', git: 'https://github.com/acme/ignored'

cookbook 'acme-base',
  git: 'https://github.com/acme/deployable-source', # trailing comment
  branch: 'main'

cookbook 'acme-gh',
  github: 'acme/chef-cookbooks',
  rel: 'cookbooks/base',
  tag: 'v2.0.0'

cookbook 'local-app', path: './cookbooks/local-app'
cookbook 'rocket-ref', :git => 'https://github.com/acme/rocket#frag', :ref => 'deadbeef'
`

	dir := t.TempDir()
	path := filepath.Join(dir, "Berksfile")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	got, err := ParseBerksfile(path, false, shared.Options{})
	if err != nil {
		t.Fatalf("ParseBerksfile() error = %v", err)
	}
	if got["lang"] != "berksfile" {
		t.Fatalf("lang = %#v, want berksfile", got["lang"])
	}
	rows, ok := got["chef_cookbooks"].([]map[string]any)
	if !ok {
		t.Fatalf("chef_cookbooks = %T, want []map[string]any", got["chef_cookbooks"])
	}
	if len(rows) != 5 {
		t.Fatalf("len(chef_cookbooks) = %d, want 5: %#v", len(rows), rows)
	}

	if rows[0]["name"] != "nginx" || rows[0]["source_kind"] != "supermarket" || rows[0]["git_source"] != "" || rows[0]["version"] != "~> 12.0" || rows[0]["line_number"] != 5 {
		t.Errorf("row[0] = %#v, want supermarket nginx at line 5", rows[0])
	}
	if rows[1]["name"] != "acme-base" || rows[1]["source_kind"] != "git" || rows[1]["git_source"] != "https://github.com/acme/deployable-source" || rows[1]["branch"] != "main" || rows[1]["line_number"] != 9 {
		t.Errorf("row[1] = %#v, want git acme-base at line 9", rows[1])
	}
	if rows[2]["name"] != "acme-gh" || rows[2]["source_kind"] != "github" || rows[2]["github"] != "acme/chef-cookbooks" || rows[2]["rel"] != "cookbooks/base" || rows[2]["tag"] != "v2.0.0" || rows[2]["line_number"] != 13 {
		t.Errorf("row[2] = %#v, want github acme-gh at line 13", rows[2])
	}
	if rows[3]["name"] != "local-app" || rows[3]["source_kind"] != "path" || rows[3]["local_path"] != "./cookbooks/local-app" || rows[3]["line_number"] != 18 {
		t.Errorf("row[3] = %#v, want path local-app at line 18", rows[3])
	}
	if rows[4]["name"] != "rocket-ref" || rows[4]["source_kind"] != "git" || rows[4]["git_source"] != "https://github.com/acme/rocket#frag" || rows[4]["ref"] != "deadbeef" || rows[4]["line_number"] != 19 {
		t.Errorf("row[4] = %#v, want git rocket-ref at line 19", rows[4])
	}

	again, err := ParseBerksfile(path, false, shared.Options{})
	if err != nil {
		t.Fatalf("second ParseBerksfile() error = %v", err)
	}
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("ParseBerksfile is non-deterministic")
	}
}

func TestParsePuppetfileAndBerksfileStripUserinfoCaseInsensitiveAndBlankLines(t *testing.T) {
	t.Parallel()

	puppetContent := `MOD 'acme-upper',
  :GIT => 'https://user:tok@github.com/org/repo.git',

  :REF => 'v1.0.0'

mod 'acme-scp',
  git: 'git@github.com:org/repo.git'
`
	puppetRows := ExtractPuppetModules(puppetContent, "Puppetfile")
	if len(puppetRows) != 2 {
		t.Fatalf("len(puppetRows) = %d, want 2: %#v", len(puppetRows), puppetRows)
	}
	if puppetRows[0]["name"] != "acme-upper" || puppetRows[0]["git_source"] != "https://github.com/org/repo.git" || puppetRows[0]["ref"] != "v1.0.0" {
		t.Errorf("puppetRows[0] = %#v", puppetRows[0])
	}
	if puppetRows[1]["name"] != "acme-scp" || puppetRows[1]["git_source"] != "git@github.com:org/repo.git" {
		t.Errorf("puppetRows[1] = %#v", puppetRows[1])
	}

	chefContent := `COOKBOOK 'acme-upper',
  GIT: 'https://user:tok@github.com/org/repo.git'

  BRANCH: 'main'

cookbook 'acme-scp',
  :git => 'git@github.com:org/repo.git'
`
	chefRows := ExtractChefCookbooks(chefContent, "Berksfile")
	if len(chefRows) != 2 {
		t.Fatalf("len(chefRows) = %d, want 2: %#v", len(chefRows), chefRows)
	}
	if chefRows[0]["name"] != "acme-upper" || chefRows[0]["git_source"] != "https://github.com/org/repo.git" || chefRows[0]["branch"] != "main" {
		t.Errorf("chefRows[0] = %#v", chefRows[0])
	}
	if chefRows[1]["name"] != "acme-scp" || chefRows[1]["git_source"] != "git@github.com:org/repo.git" {
		t.Errorf("chefRows[1] = %#v", chefRows[1])
	}
}
