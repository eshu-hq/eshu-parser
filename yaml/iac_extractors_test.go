// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseCrossplanePackagesInstallAndMeta(t *testing.T) {
	t.Parallel()

	installPath := writeYAMLTestFile(t, "configuration-install.yaml", `apiVersion: pkg.crossplane.io/v1
kind: Configuration
metadata:
  name: platform-config-base
spec:
  package: ghcr.io/acme/crossplane-config-base:v1.0.0
---
apiVersion: pkg.crossplane.io/v1beta1
kind: DeploymentRuntimeConfig
metadata:
  name: runtime-cfg
spec:
  package: should-be-ignored
---
apiVersion: pkg.crossplane.io/v1
kind: Function
metadata:
  name: fn-patch
spec:
  package: xpkg.upbound.io/crossplane-contrib/function-patch-and-transform:v0.7.0
`)
	got, err := Parse(installPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(install) error = %v", err)
	}
	pkgs := yamlBucketForTest(t, got, "crossplane_packages")
	if len(pkgs) != 2 {
		t.Fatalf("len(crossplane_packages) = %d, want 2: %#v", len(pkgs), pkgs)
	}
	if pkgs[0]["package"] != "ghcr.io/acme/crossplane-config-base:v1.0.0" || pkgs[0]["ref_kind"] != "crossplane_package_install" || pkgs[0]["line_number"] != 6 {
		t.Errorf("pkgs[0] = %#v, want config install at line 6", pkgs[0])
	}
	if pkgs[1]["package"] != "xpkg.upbound.io/crossplane-contrib/function-patch-and-transform:v0.7.0" || pkgs[1]["package_kind"] != "Function" || pkgs[1]["line_number"] != 20 {
		t.Errorf("pkgs[1] = %#v, want function install at line 20", pkgs[1])
	}

	metaPath := writeYAMLTestFile(t, "crossplane.yaml", `apiVersion: meta.pkg.crossplane.io/v1
kind: Configuration
metadata:
  name: platform-packages
spec:
  dependsOn:
    - configuration: ghcr.io/acme/crossplane-config-network
      version: ">=v1.0.0"
    - provider: xpkg.upbound.io/crossplane-contrib/provider-aws
      version: ">=v1.0.0"
    - package: ghcr.io/acme/fn-kcl
      kind: Function
      version: ">=v0.2.0"
`)
	gotMeta, err := Parse(metaPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(meta) error = %v", err)
	}
	deps := yamlBucketForTest(t, gotMeta, "crossplane_packages")
	if len(deps) != 3 {
		t.Fatalf("len(crossplane_packages) = %d, want 3: %#v", len(deps), deps)
	}
	if deps[0]["package"] != "ghcr.io/acme/crossplane-config-network" || deps[0]["package_kind"] != "Configuration" || deps[0]["line_number"] != 7 {
		t.Errorf("deps[0] = %#v, want Configuration at line 7", deps[0])
	}
	if deps[1]["package"] != "xpkg.upbound.io/crossplane-contrib/provider-aws" || deps[1]["package_kind"] != "Provider" || deps[1]["line_number"] != 9 {
		t.Errorf("deps[1] = %#v, want Provider at line 9", deps[1])
	}
	if deps[2]["package"] != "ghcr.io/acme/fn-kcl" || deps[2]["package_kind"] != "Function" || deps[2]["line_number"] != 11 {
		t.Errorf("deps[2] = %#v, want Function at line 11", deps[2])
	}
}

func TestParseDockerComposeServices(t *testing.T) {
	t.Parallel()

	path := writeYAMLTestFile(t, "compose.prod.yaml", `# docker compose
services:
  api:
    build:
      context: ./services/api
    image: ghcr.io/acme/api:1.2.0
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_started
  worker:
    build: ./services/worker
    depends_on:
      - api
      - redis
`)
	got, err := Parse(path, false, Options{})
	if err != nil {
		t.Fatalf("Parse(compose) error = %v", err)
	}
	svcs := yamlBucketForTest(t, got, "docker_compose_services")
	if len(svcs) != 2 {
		t.Fatalf("len(docker_compose_services) = %d, want 2: %#v", len(svcs), svcs)
	}
	if svcs[0]["name"] != "api" || svcs[0]["line_number"] != 3 || svcs[0]["build_context"] != "./services/api" || svcs[0]["image"] != "ghcr.io/acme/api:1.2.0" {
		t.Errorf("svcs[0] = %#v", svcs[0])
	}
	if !reflect.DeepEqual(svcs[0]["depends_on"], []string{"db", "redis"}) {
		t.Errorf("api depends_on = %#v, want [db redis]", svcs[0]["depends_on"])
	}
	if svcs[1]["name"] != "worker" || svcs[1]["line_number"] != 12 || svcs[1]["build_context"] != "./services/worker" {
		t.Errorf("svcs[1] = %#v", svcs[1])
	}
	if !reflect.DeepEqual(svcs[1]["depends_on"], []string{"api", "redis"}) {
		t.Errorf("worker depends_on = %#v, want [api redis]", svcs[1]["depends_on"])
	}
}

func TestParseGitHubActionsWorkflowAndCompositeAction(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	wfPath := filepath.Join(dir, ".github", "workflows", "deploy.yml")
	if err := os.MkdirAll(filepath.Dir(wfPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	wf := `name: Deploy
on: [push]
jobs:
  call-local:
    uses: ./.github/workflows/reusable.yml
  call-remote:
    uses: acme/platform-ci/.github/workflows/deploy.yml@0123456789abcdef0123456789abcdef01234567
    with:
      workflow_input_repository: acme/service-config
      automation-repo: acme/deploy-scripts
  build:
    runs-on: ubuntu-latest
    if: ${{ github.ref == 'refs/heads/main' }}
    steps:
      - uses: actions/checkout@v4
        with:
          repository: acme/shared-infra
      - uses: acme/setup-tools/go@v2
      - uses: docker://alpine:3.20
      - uses: ./local-action
`
	if err := os.WriteFile(wfPath, []byte(wf), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	got, err := Parse(wfPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(workflow) error = %v", err)
	}
	refs := yamlBucketForTest(t, got, "github_actions_references")
	if len(refs) != 6 {
		t.Fatalf("len(github_actions_references) = %d, want 6: %#v", len(refs), refs)
	}

	byKind := map[string][]map[string]any{}
	for _, r := range refs {
		byKind[r["ref_kind"].(string)] = append(byKind[r["ref_kind"].(string)], r)
	}
	if len(byKind["local_reusable_workflow"]) != 1 || byKind["local_reusable_workflow"][0]["workflow_path"] != ".github/workflows/reusable.yml" {
		t.Errorf("local_reusable_workflow = %#v", byKind["local_reusable_workflow"])
	}
	if len(byKind["reusable_workflow"]) != 1 || byKind["reusable_workflow"][0]["repo"] != "acme/platform-ci" || byKind["reusable_workflow"][0]["pinned"] != true {
		t.Errorf("reusable_workflow = %#v", byKind["reusable_workflow"])
	}
	if len(byKind["workflow_input_repository"]) != 2 {
		t.Errorf("workflow_input_repository = %#v, want 2", byKind["workflow_input_repository"])
	}
	if len(byKind["checkout_repository"]) != 1 || byKind["checkout_repository"][0]["name"] != "acme/shared-infra" || byKind["checkout_repository"][0]["line_number"] != 17 {
		t.Errorf("checkout_repository = %#v", byKind["checkout_repository"])
	}
	if len(byKind["action"]) != 1 || byKind["action"][0]["action_repository"] != "acme/setup-tools/go" || byKind["action"][0]["repo"] != "acme/setup-tools" || byKind["action"][0]["action_path"] != "go" || byKind["action"][0]["pinned"] != false {
		t.Errorf("action = %#v", byKind["action"])
	}

	actionPath := writeYAMLTestFile(t, "action.yml", `name: Composite
runs:
  using: composite
  steps:
    - uses: actions/checkout@v4
      with:
        repository: acme/composite-config
    - uses: hashicorp/setup-terraform@v3
`)
	gotAction, err := Parse(actionPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(action.yml) error = %v", err)
	}
	actionRefs := yamlBucketForTest(t, gotAction, "github_actions_references")
	if len(actionRefs) != 2 {
		t.Fatalf("len(action.yml refs) = %d, want 2: %#v", len(actionRefs), actionRefs)
	}
}

func TestParseSaltGitFSRemotesAndNegatives(t *testing.T) {
	t.Parallel()

	saltPath := writeYAMLTestFile(t, "master.yaml", `fileserver_backend:
  - gitfs
gitfs_provider: pygit2
gitfs_remotes:
  - https://github.com/acme/deployable-source
  - https://github.com/acme/network-formulas:
      - root: salt
      - base: main
      - api_token: SHOULD_BE_OMITTED
`)
	got, err := Parse(saltPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(master.yaml) error = %v", err)
	}
	remotes := yamlBucketForTest(t, got, "salt_gitfs_remotes")
	if len(remotes) != 2 {
		t.Fatalf("len(salt_gitfs_remotes) = %d, want 2: %#v", len(remotes), remotes)
	}
	if remotes[0]["git_source"] != "https://github.com/acme/deployable-source" || remotes[0]["line_number"] != 5 {
		t.Errorf("remotes[0] = %#v", remotes[0])
	}
	if remotes[1]["git_source"] != "https://github.com/acme/network-formulas" || remotes[1]["line_number"] != 6 {
		t.Errorf("remotes[1] = %#v", remotes[1])
	}
	opts, _ := remotes[1]["options"].(map[string]string)
	if opts["root"] != "salt" || opts["base"] != "main" {
		t.Errorf("remotes[1].options = %#v", opts)
	}
	if _, leaked := opts["api_token"]; leaked {
		t.Fatalf("secret option leaked into salt_gitfs_remotes: %#v", opts)
	}
	params, ok := got["config_params"].(map[string]string)
	if !ok || params["gitfs_provider"] != "pygit2" {
		t.Fatalf("salt config_params = %#v, want gitfs_provider=pygit2", got["config_params"])
	}

	negPath := writeYAMLTestFile(t, "nested.yaml", `# gitfs_remotes:
#   - https://github.com/acme/commented
nested:
  gitfs_remotes:
    - https://github.com/acme/nested-not-salt
`)
	gotNeg, err := Parse(negPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(nested.yaml) error = %v", err)
	}
	if rem := yamlBucketForTest(t, gotNeg, "salt_gitfs_remotes"); len(rem) != 0 {
		t.Fatalf("nested/commented salt_gitfs_remotes = %#v, want empty", rem)
	}
}

func TestParseHelmChartHomeAndSourcesAndArgoConfigParams(t *testing.T) {
	t.Parallel()

	chartWithMeta := writeYAMLTestFile(t, "Chart.yaml", `apiVersion: v2
name: payments-chart
version: 1.2.3
home: https://github.com/acme/payments
sources:
  - https://github.com/acme/payments
  - https://github.com/acme/payments-worker
`)
	got, err := Parse(chartWithMeta, false, Options{})
	if err != nil {
		t.Fatalf("Parse(Chart.yaml) error = %v", err)
	}
	charts := yamlBucketForTest(t, got, "helm_charts")
	if len(charts) != 1 {
		t.Fatalf("len(helm_charts) = %d, want 1", len(charts))
	}
	if charts[0]["home"] != "https://github.com/acme/payments" {
		t.Errorf("home = %#v", charts[0]["home"])
	}
	if !reflect.DeepEqual(charts[0]["sources"], []string{"https://github.com/acme/payments", "https://github.com/acme/payments-worker"}) {
		t.Errorf("sources = %#v", charts[0]["sources"])
	}

	chartMinimal := writeYAMLTestFile(t, "Chart.yaml", `apiVersion: v2
name: minimal-chart
version: 0.1.0
`)
	gotMin, err := Parse(chartMinimal, false, Options{})
	if err != nil {
		t.Fatalf("Parse(minimal Chart.yaml) error = %v", err)
	}
	minCharts := yamlBucketForTest(t, gotMin, "helm_charts")
	if _, hasHome := minCharts[0]["home"]; !hasHome || minCharts[0]["home"] != "" {
		t.Errorf("minimal Chart.yaml home = %#v, want empty string present", minCharts[0]["home"])
	}
	if srcs, ok := minCharts[0]["sources"].([]string); !ok || len(srcs) != 0 {
		t.Errorf("minimal Chart.yaml sources = %#v, want empty []string present", minCharts[0]["sources"])
	}

	appSetPath := writeYAMLTestFile(t, "appset.yaml", `apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: templated-set
spec:
  generators:
    - git:
        repoURL: https://github.com/acme/gitops.git
        files:
          - path: apps/*/config.yaml
  template:
    spec:
      sources:
        - repoURL: "{{ .git.repoURL }}"
          path: "charts/{{ .service }}"
        - repoURL: https://github.com/acme/shared-charts.git
          chart: common
`)
	gotSet, err := Parse(appSetPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(appset.yaml) error = %v", err)
	}
	sets := yamlBucketForTest(t, gotSet, "argocd_applicationsets")
	if len(sets) != 1 {
		t.Fatalf("len(argocd_applicationsets) = %d, want 1", len(sets))
	}
	if sets[0]["template_source_repos"] != "{{ .git.repoURL }},https://github.com/acme/shared-charts.git" {
		t.Errorf("template_source_repos = %#v", sets[0]["template_source_repos"])
	}
	if sets[0]["source_repos"] != "https://github.com/acme/gitops.git,https://github.com/acme/shared-charts.git" {
		t.Errorf("source_repos = %#v", sets[0]["source_repos"])
	}

	cfgPath := writeYAMLTestFile(t, "config.yaml", `service: orders
git:
  repoURL: https://github.com/acme/orders.git
db_password: SUPER_SECRET_PASSWORD
`)
	gotCfg, err := Parse(cfgPath, false, Options{})
	if err != nil {
		t.Fatalf("Parse(config.yaml) error = %v", err)
	}
	params, ok := gotCfg["config_params"].(map[string]string)
	if !ok {
		t.Fatalf("config_params = %T, want map[string]string", gotCfg["config_params"])
	}
	if params["service"] != "orders" || params["git.repoURL"] != "https://github.com/acme/orders.git" {
		t.Errorf("config_params = %#v", params)
	}
	if _, leaked := params["db_password"]; leaked {
		t.Fatalf("secret key leaked into config_params: %#v", params)
	}
}
