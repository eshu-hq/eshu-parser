// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseYAMLConfigParamsAndArgoListDropSecretValuesAndSignalTruncation(t *testing.T) {
	t.Parallel()

	cfgPath := writeYAMLTestFile(t, "app-config.yaml", `service: orders
db_pass: hunter2
smtp_pwd: hunter3
dbPass: hunter4
api_auth: hunter5
aws_val: AKIAIOSFODNN7EXAMPLE
stripe_val: sk_live_1234567890
database_url: postgres://user:s3cret@db/x
spring:
  datasource:
    url: jdbc:postgresql://db/x?user=a&password=hunter2
connection_string: Server=a;Password=zzz
odbc_dsn: Server=a;Pwd=zzz
endpoint: https://api.example.com/v1?token=abc123
vault_secret: "$ANSIBLE_VAULT;1.1;AES256\n313233"
redacted_val: REDACTED_GENERIC_SECRET
git_scp: git@github.com:org/repo.git
`)
	got, err := Parse(cfgPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(app-config.yaml) error = %v", err)
	}
	params, ok := got["config_params"].(map[string]string)
	if !ok {
		t.Fatalf("config_params = %T, want map[string]string", got["config_params"])
	}
	for _, k := range []string{"db_pass", "smtp_pwd", "dbPass", "api_auth", "aws_val", "stripe_val", "database_url", "spring.datasource.url", "connection_string", "odbc_dsn", "endpoint", "vault_secret", "redacted_val"} {
		if val, leaked := params[k]; leaked {
			t.Fatalf("secret value leaked into config_params[%q] = %q", k, val)
		}
	}
	if params["service"] != "orders" || params["git_scp"] != "git@github.com:org/repo.git" {
		t.Fatalf("safe config_params = %#v", params)
	}
	if _, truncated := got["config_params_truncated"]; truncated {
		t.Fatalf("secret screening should not set config_params_truncated")
	}

	// Oversized value (>512 chars) sets config_params_truncated: true.
	overPath := writeYAMLTestFile(t, "oversize.yaml", "ok: yes\nbig: "+strings.Repeat("x", 520)+"\n")
	gotOver, err := Parse(overPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(oversize.yaml) error = %v", err)
	}
	if gotOver["config_params_truncated"] != true {
		t.Fatalf("oversize config_params_truncated = %#v, want true", gotOver["config_params_truncated"])
	}

	// >256 entries sets config_params_truncated: true; exactly 256 does not.
	var exactBuf, overBuf strings.Builder
	for i := 0; i < 256; i++ {
		fmt.Fprintf(&exactBuf, "k%03d: v%d\n", i, i)
	}
	for i := 0; i < 260; i++ {
		fmt.Fprintf(&overBuf, "k%03d: v%d\n", i, i)
	}
	exactPath := writeYAMLTestFile(t, "exact256.yaml", exactBuf.String())
	gotExact, err := Parse(exactPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(exact256.yaml) error = %v", err)
	}
	if _, truncated := gotExact["config_params_truncated"]; truncated {
		t.Fatalf("exact 256 entries should not set config_params_truncated")
	}
	capPath := writeYAMLTestFile(t, "over256.yaml", overBuf.String())
	gotCap, err := Parse(capPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(over256.yaml) error = %v", err)
	}
	if gotCap["config_params_truncated"] != true {
		t.Fatalf("260 entries config_params_truncated = %#v, want true", gotCap["config_params_truncated"])
	}

	// Argo CD ApplicationSet list.elements must also screen secret values.
	appSetPath := writeYAMLTestFile(t, "appset-list.yaml", `apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: list-set
spec:
  generators:
    - list:
        elements:
          - cluster: prod
            database_url: postgres://user:s3cret@db/x
            connection_string: Server=a;Password=zzz
  template:
    spec:
      source:
        repoURL: https://github.com/acme/repo.git
        path: apps/{{cluster}}
`)
	gotSet, err := Parse(appSetPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(appset-list.yaml) error = %v", err)
	}
	sets := yamlBucketForTest(t, gotSet, "argocd_applicationsets")
	elems, _ := sets[0]["generator_list_elements"].([]map[string]string)
	if len(elems) != 1 || elems[0]["cluster"] != "prod" {
		t.Fatalf("generator_list_elements = %#v", elems)
	}
	if _, leaked := elems[0]["database_url"]; leaked {
		t.Fatalf("database_url secret leaked into Argo list element: %#v", elems[0])
	}
	if _, leaked := elems[0]["connection_string"]; leaked {
		t.Fatalf("connection_string secret leaked into Argo list element: %#v", elems[0])
	}
}

func TestParseYAMLURLUserinfoStrippedAndArgoSecretNamePreserved(t *testing.T) {
	t.Parallel()

	// Argo CD Application + ApplicationSet (including repo named "token-service")
	argoPath := writeYAMLTestFile(t, "argo-urls.yaml", `apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: token-app
spec:
  source:
    repoURL: https://user:tok@github.com/org/repo.git
    path: deploy/prod
  sources:
    - repoURL: git@github.com:org/repo.git
      path: overlays/prod
---
apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: token-set
spec:
  generators:
    - git:
        repoURL: https://user:tok@github.com/org/gitops.git
        files:
          - path: apps/*/config.yaml
  template:
    spec:
      sources:
        - repoURL: https://user:tok@github.com/org/token-service.git
          path: charts/token
        - repoURL: git@github.com:org/repo.git
          path: charts/scp
`)
	gotArgo, err := Parse(argoPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(argo-urls.yaml) error = %v", err)
	}
	apps := yamlBucketForTest(t, gotArgo, "argocd_applications")
	if apps[0]["source_repo"] != "https://github.com/org/repo.git" {
		t.Errorf("app source_repo = %#v, want stripped URL", apps[0]["source_repo"])
	}
	if apps[0]["source_repos"] != "https://github.com/org/repo.git,git@github.com:org/repo.git" {
		t.Errorf("app source_repos = %#v", apps[0]["source_repos"])
	}
	sets := yamlBucketForTest(t, gotArgo, "argocd_applicationsets")
	if sets[0]["generator_source_repos"] != "https://github.com/org/gitops.git" {
		t.Errorf("appset generator_source_repos = %#v", sets[0]["generator_source_repos"])
	}
	tplSources, _ := sets[0]["template_sources"].([]map[string]any)
	if len(tplSources) != 2 {
		t.Fatalf("template_sources = %#v, want 2", tplSources)
	}
	if tplSources[0]["repo_url"] != "https://github.com/org/token-service.git" {
		t.Errorf("template_sources[0].repo_url = %#v, want https://github.com/org/token-service.git", tplSources[0]["repo_url"])
	}
	if tplSources[1]["repo_url"] != "git@github.com:org/repo.git" {
		t.Errorf("template_sources[1].repo_url = %#v, want scp URL intact", tplSources[1]["repo_url"])
	}

	// Helm Chart.yaml home/sources
	chartPath := writeYAMLTestFile(t, "Chart.yaml", `apiVersion: v2
name: chart-urls
version: 1.0.0
home: https://user:tok@github.com/org/repo.git
sources:
  - https://user:tok@github.com/org/repo.git
  - git@github.com:org/repo.git
  - 12345
`)
	gotChart, err := Parse(chartPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(Chart.yaml) error = %v", err)
	}
	charts := yamlBucketForTest(t, gotChart, "helm_charts")
	if charts[0]["home"] != "https://github.com/org/repo.git" {
		t.Errorf("Chart home = %#v", charts[0]["home"])
	}
	wantSources := []string{"https://github.com/org/repo.git", "git@github.com:org/repo.git"}
	if !reflect.DeepEqual(charts[0]["sources"], wantSources) {
		t.Errorf("Chart sources = %#v, want %#v", charts[0]["sources"], wantSources)
	}
}

func TestParseSaltMultiKeyMappingDedupUserinfoAndNonStringScalars(t *testing.T) {
	t.Parallel()

	saltPath := writeYAMLTestFile(t, "master.yaml", `gitfs_remotes:
  - https://user:tok@github.com/org/repo.git
  - https://github.com/org/repo.git
  - git@github.com:org/repo.git
  - https://user:tok@github.com/org/multi-key:
    root: salt
    base: main
  - 12345
  - null
  - [nested, list]
`)
	got, err := Parse(saltPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(master.yaml) error = %v", err)
	}
	remotes := yamlBucketForTest(t, got, "salt_gitfs_remotes")
	if len(remotes) != 3 {
		t.Fatalf("len(salt_gitfs_remotes) = %d, want 3 (deduped, non-strings skipped, multi-key included): %#v", len(remotes), remotes)
	}
	if remotes[0]["name"] != "https://github.com/org/repo.git" || remotes[0]["git_source"] != "https://github.com/org/repo.git" {
		t.Errorf("remotes[0] = %#v", remotes[0])
	}
	if remotes[1]["name"] != "git@github.com:org/repo.git" || remotes[1]["git_source"] != "git@github.com:org/repo.git" {
		t.Errorf("remotes[1] = %#v", remotes[1])
	}
	if remotes[2]["name"] != "https://github.com/org/multi-key" || remotes[2]["git_source"] != "https://github.com/org/multi-key" {
		t.Errorf("remotes[2] = %#v", remotes[2])
	}
	opts, _ := remotes[2]["options"].(map[string]string)
	if opts["root"] != "salt" || opts["base"] != "main" {
		t.Errorf("remotes[2].options = %#v", opts)
	}
}

func TestParseGitHubActionsParity64HexBareCheckoutAndPaths(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	wfPath := filepath.Join(dir, ".github", "workflows", "ci.yml")
	if err := os.MkdirAll(filepath.Dir(wfPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	sha64 := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	wf := `name: CI
on: [push]
jobs:
  local-leading-slash:
    uses: /.github/workflows/shared.yml@main
  remote-sha64:
    uses: acme/ci/.github/workflows/build.yml@` + sha64 + `
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout
      - uses: actions/checkout@v4
      - uses: acme/sha64-action@` + sha64 + `
`
	if err := os.WriteFile(wfPath, []byte(wf), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	got, err := Parse(wfPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	refs := yamlBucketForTest(t, got, "github_actions_references")
	byKind := map[string][]map[string]any{}
	for _, r := range refs {
		byKind[r["ref_kind"].(string)] = append(byKind[r["ref_kind"].(string)], r)
	}
	if len(byKind["local_reusable_workflow"]) != 1 || byKind["local_reusable_workflow"][0]["workflow_path"] != ".github/workflows/shared.yml" {
		t.Errorf("local_reusable_workflow = %#v, want .github/workflows/shared.yml", byKind["local_reusable_workflow"])
	}
	if len(byKind["reusable_workflow"]) != 1 || byKind["reusable_workflow"][0]["pinned"] != true {
		t.Errorf("reusable_workflow (64-hex) = %#v, want pinned=true", byKind["reusable_workflow"])
	}
	if len(byKind["checkout_repository"]) != 0 {
		t.Errorf("checkout_repository = %#v, want 0", byKind["checkout_repository"])
	}
	if len(byKind["action"]) != 2 {
		t.Fatalf("action rows = %#v, want 2 (bare actions/checkout + sha64-action)", byKind["action"])
	}
	if byKind["action"][0]["action_repository"] != "actions/checkout" || byKind["action"][0]["pinned"] != false {
		t.Errorf("bare checkout action row = %#v", byKind["action"][0])
	}
	if byKind["action"][1]["action_repository"] != "acme/sha64-action" || byKind["action"][1]["pinned"] != true {
		t.Errorf("sha64 action row = %#v, want pinned=true", byKind["action"][1])
	}

	// Nested workflow subdirectory and bare extension must not match isGitHubActionsWorkflowPath.
	if isGitHubActionsWorkflowPath(".github/workflows/team/ci.yml") {
		t.Errorf("nested workflow path should be rejected")
	}
	if isGitHubActionsWorkflowPath(".github/workflows/.yml") {
		t.Errorf("empty basename workflow path should be rejected")
	}
	if !isGitHubActionsWorkflowPath("/.github/workflows/ci.yml") {
		t.Errorf("leading-slash workflow path should be accepted")
	}
}

func TestParseCrossplaneRawKindAndComposeNonStringScalars(t *testing.T) {
	t.Parallel()

	metaPath := writeYAMLTestFile(t, "crossplane-raw.yaml", `apiVersion: meta.pkg.crossplane.io/v1
kind: Configuration
metadata:
  name: raw-kind-pkg
spec:
  dependsOn:
    - package: ghcr.io/acme/unknown-kind-pkg
    - package:
        nested: map
    - configuration: 12345
---
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata:
  name: non-string-install
spec:
  package:
    bad: map
`)
	gotCP, err := Parse(metaPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(crossplane-raw.yaml) error = %v", err)
	}
	pkgs := yamlBucketForTest(t, gotCP, "crossplane_packages")
	if len(pkgs) != 1 {
		t.Fatalf("len(crossplane_packages) = %d, want 1 (non-string scalars rejected): %#v", len(pkgs), pkgs)
	}
	if pkgs[0]["package_kind"] != "" {
		t.Errorf("package_kind = %#v, want raw empty string (not defaulted to Configuration)", pkgs[0]["package_kind"])
	}

	composePath := writeYAMLTestFile(t, "compose.yaml", `services:
  api:
    image:
      repo: not-a-scalar
    build:
      context: 12345
    depends_on:
      - db
      - 999
      - { bad: map }
      - null
`)
	gotCompose, err := Parse(composePath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(compose.yaml) error = %v", err)
	}
	svcs := yamlBucketForTest(t, gotCompose, "docker_compose_services")
	if len(svcs) != 1 {
		t.Fatalf("len(docker_compose_services) = %d, want 1", len(svcs))
	}
	if _, hasImg := svcs[0]["image"]; hasImg {
		t.Errorf("non-string image was stringified: %#v", svcs[0]["image"])
	}
	if _, hasCtx := svcs[0]["build_context"]; hasCtx {
		t.Errorf("non-string build.context was stringified: %#v", svcs[0]["build_context"])
	}
	if !reflect.DeepEqual(svcs[0]["depends_on"], []string{"db"}) {
		t.Errorf("depends_on = %#v, want [db] only", svcs[0]["depends_on"])
	}
}
