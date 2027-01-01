// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package groovy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
)

func TestPipelineMetadataExtractsGitHubReposAndSharedLibraryRefs(t *testing.T) {
	t.Parallel()

	source := `@Library('controller-pipelines@main') _
@Library(['shared-lib@v2', 'plain-lib']) _
// Commented URL must be ignored: https://github.com/acme/commented-out.git
/* Block comment:
   @Library('commented-lib@v1') _
   https://github.com/acme/block-commented.git
*/
def automationRepo = 'https://github.com/eshu-hq/automation-configs.git'

pipeline {
  agent any
  stages {
    stage('Checkout') {
      steps {
        git url: 'https://github.com/acme/deployable-source', branch: 'main'
        sh 'git clone git@github.com:acme/ops-scripts.git'
      }
    }
  }
}
`
	got := PipelineMetadata(source)

	if len(got.SharedLibraryReferences) != 3 {
		t.Fatalf("len(SharedLibraryReferences) = %d, want 3: %#v", len(got.SharedLibraryReferences), got.SharedLibraryReferences)
	}
	if got.SharedLibraryReferences[0].Name != "controller-pipelines" || got.SharedLibraryReferences[0].VersionPin != "main" || got.SharedLibraryReferences[0].LineNumber != 1 {
		t.Errorf("lib[0] = %+v", got.SharedLibraryReferences[0])
	}
	if got.SharedLibraryReferences[1].Name != "shared-lib" || got.SharedLibraryReferences[1].VersionPin != "v2" || got.SharedLibraryReferences[1].LineNumber != 2 {
		t.Errorf("lib[1] = %+v", got.SharedLibraryReferences[1])
	}
	if got.SharedLibraryReferences[2].Name != "plain-lib" || got.SharedLibraryReferences[2].VersionPin != "" || got.SharedLibraryReferences[2].LineNumber != 2 {
		t.Errorf("lib[2] = %+v", got.SharedLibraryReferences[2])
	}

	if len(got.GitHubRepositories) != 3 {
		t.Fatalf("len(GitHubRepositories) = %d, want 3: %#v", len(got.GitHubRepositories), got.GitHubRepositories)
	}
	if got.GitHubRepositories[0].RepoRef != "eshu-hq/automation-configs" || got.GitHubRepositories[0].RepoName != "automation-configs" || got.GitHubRepositories[0].LineNumber != 8 {
		t.Errorf("repo[0] = %+v", got.GitHubRepositories[0])
	}
	if got.GitHubRepositories[1].RepoRef != "acme/deployable-source" || got.GitHubRepositories[1].LineNumber != 15 {
		t.Errorf("repo[1] = %+v", got.GitHubRepositories[1])
	}
	if got.GitHubRepositories[2].RepoRef != "acme/ops-scripts" || got.GitHubRepositories[2].LineNumber != 16 {
		t.Errorf("repo[2] = %+v", got.GitHubRepositories[2])
	}

	mapped := got.Map()
	if repos, ok := mapped["github_repositories"].([]map[string]any); !ok || len(repos) != 3 {
		t.Fatalf("Map()[github_repositories] = %#v, want 3 rows", mapped["github_repositories"])
	}
	if libs, ok := mapped["shared_library_references"].([]map[string]any); !ok || len(libs) != 3 {
		t.Fatalf("Map()[shared_library_references] = %#v, want 3 rows", mapped["shared_library_references"])
	}
}

func TestParseNonJenkinsGroovyDoesNotEmitGitHubOrLibraryRefs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	srcFile := filepath.Join(root, "src", "Helper.groovy")
	if err := os.MkdirAll(filepath.Dir(srcFile), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(srcFile, []byte(`class Helper {
  String url = 'https://github.com/acme/not-a-jenkinsfile.git'
}
`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	got, err := Parse(srcFile, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if _, exists := got["github_repositories"]; exists {
		t.Fatalf("non-Jenkins .groovy emitted github_repositories: %#v", got["github_repositories"])
	}
	if _, exists := got["shared_library_references"]; exists {
		t.Fatalf("non-Jenkins .groovy emitted shared_library_references: %#v", got["shared_library_references"])
	}
}
