// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package parser

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultEngineEcosystemFixturesIaCExtractors(t *testing.T) {
	t.Parallel()

	engine, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error = %v", err)
	}

	fixture := func(rel ...string) (string, string) {
		parts := append([]string{"testdata", "fixtures", "ecosystems"}, rel...)
		abs, err := filepath.Abs(filepath.Join(parts...))
		if err != nil {
			t.Fatalf("filepath.Abs() error = %v", err)
		}
		repoRoot, err := filepath.Abs(filepath.Join("testdata", "fixtures", "ecosystems", rel[0]))
		if err != nil {
			t.Fatalf("filepath.Abs(repoRoot) error = %v", err)
		}
		return repoRoot, abs
	}

	t.Run("puppetfile", func(t *testing.T) {
		t.Parallel()
		root, file := fixture("puppet-platform-modules", "Puppetfile")
		got, err := engine.ParsePath(root, file, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		rows := got["puppet_modules"].([]map[string]any)
		if len(rows) != 2 {
			t.Fatalf("len(puppet_modules) = %d, want 2: %#v", len(rows), rows)
		}
		if rows[0]["name"] != "puppetlabs-stdlib" || rows[0]["source_kind"] != "forge" || rows[0]["git_source"] != "" {
			t.Errorf("row[0] = %#v", rows[0])
		}
		if rows[1]["name"] != "acme-base" || rows[1]["source_kind"] != "git" || rows[1]["git_source"] != "https://github.com/acme/deployable-source" || rows[1]["ref"] != "v1.0.0" {
			t.Errorf("row[1] = %#v", rows[1])
		}
	})

	t.Run("berksfile", func(t *testing.T) {
		t.Parallel()
		root, file := fixture("chef-cookbooks", "Berksfile")
		got, err := engine.ParsePath(root, file, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		rows := got["chef_cookbooks"].([]map[string]any)
		if len(rows) != 2 {
			t.Fatalf("len(chef_cookbooks) = %d, want 2: %#v", len(rows), rows)
		}
		if rows[0]["name"] != "nginx" || rows[0]["source_kind"] != "supermarket" || rows[0]["git_source"] != "" {
			t.Errorf("row[0] = %#v", rows[0])
		}
		if rows[1]["name"] != "acme-base" || rows[1]["source_kind"] != "git" || rows[1]["git_source"] != "https://github.com/acme/deployable-source" || rows[1]["branch"] != "main" {
			t.Errorf("row[1] = %#v", rows[1])
		}
	})

	t.Run("salt_master", func(t *testing.T) {
		t.Parallel()
		root, file := fixture("salt-formulas", "master.yaml")
		got, err := engine.ParsePath(root, file, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath() error = %v", err)
		}
		rows := got["salt_gitfs_remotes"].([]map[string]any)
		if len(rows) != 2 {
			t.Fatalf("len(salt_gitfs_remotes) = %d, want 2: %#v", len(rows), rows)
		}
		if rows[0]["git_source"] != "https://github.com/acme/deployable-source" || rows[1]["git_source"] != "https://github.com/acme/network-formulas" {
			t.Errorf("salt_gitfs_remotes = %#v", rows)
		}
	})

	t.Run("crossplane_packages", func(t *testing.T) {
		t.Parallel()
		root, metaFile := fixture("crossplane-platform-packages", "crossplane.yaml")
		gotMeta, err := engine.ParsePath(root, metaFile, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath(crossplane.yaml) error = %v", err)
		}
		if deps := gotMeta["crossplane_packages"].([]map[string]any); len(deps) != 2 {
			t.Fatalf("len(meta crossplane_packages) = %d, want 2: %#v", len(deps), deps)
		}
		_, installFile := fixture("crossplane-platform-packages", "packages", "configuration-install.yaml")
		gotInstall, err := engine.ParsePath(root, installFile, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath(configuration-install.yaml) error = %v", err)
		}
		if installs := gotInstall["crossplane_packages"].([]map[string]any); len(installs) != 2 {
			t.Fatalf("len(install crossplane_packages) = %d, want 2: %#v", len(installs), installs)
		}
	})

	t.Run("ansible_playbooks", func(t *testing.T) {
		t.Parallel()
		root, siteFile := fixture("ansible-platform-playbooks", "playbooks", "site.yml")
		got, err := engine.ParsePath(root, siteFile, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath(site.yml) error = %v", err)
		}
		if got["ansible_vault"] != false {
			t.Errorf("ansible_vault = %#v, want false", got["ansible_vault"])
		}
		refs := got["ansible_role_references"].([]map[string]any)
		if len(refs) != 1 || refs[0]["role_name"] != "base" || refs[0]["source_ref"] != "https://github.com/acme/ansible-shared-roles.git" {
			t.Errorf("site.yml ansible_role_references = %#v", refs)
		}

		root2, deployFile := fixture("ansible_jenkins_automation", "deploy.yml")
		got2, err := engine.ParsePath(root2, deployFile, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath(deploy.yml) error = %v", err)
		}
		refs2 := got2["ansible_role_references"].([]map[string]any)
		if len(refs2) != 3 {
			t.Fatalf("deploy.yml ansible_role_references = %#v, want 3", refs2)
		}
	})

	t.Run("jenkins_files", func(t *testing.T) {
		t.Parallel()
		root, jf1 := fixture("ansible_jenkins_automation", "Jenkinsfile")
		got1, err := engine.ParsePath(root, jf1, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath(ansible_jenkins_automation/Jenkinsfile) error = %v", err)
		}
		libs := got1["shared_library_references"].([]map[string]any)
		if len(libs) != 1 || libs[0]["name"] != "controller-pipelines" || libs[0]["version_pin"] != "main" {
			t.Errorf("shared_library_references = %#v", libs)
		}
		repos := got1["github_repositories"].([]map[string]any)
		if len(repos) != 1 || repos[0]["repo_ref"] != "eshu-hq/automation-configs" {
			t.Errorf("github_repositories = %#v", repos)
		}

		root2, jf2 := fixture("jenkins-ci-pipelines", "Jenkinsfile")
		got2, err := engine.ParsePath(root2, jf2, false, Options{})
		if err != nil {
			t.Fatalf("ParsePath(jenkins-ci-pipelines/Jenkinsfile) error = %v", err)
		}
		repos2 := got2["github_repositories"].([]map[string]any)
		if len(repos2) != 1 || repos2[0]["repo_ref"] != "acme/deployable-source" {
			t.Errorf("jenkins-ci-pipelines github_repositories = %#v", repos2)
		}
		// Determinism check across repeated Engine.ParsePath calls
		got2Again, err := engine.ParsePath(root2, jf2, false, Options{})
		if err != nil {
			t.Fatalf("second ParsePath() error = %v", err)
		}
		if !reflect.DeepEqual(got2, got2Again) {
			t.Fatalf("ParsePath(Jenkinsfile) is non-deterministic")
		}
	})
}
