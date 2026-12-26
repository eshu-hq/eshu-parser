// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package yaml

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-parser/shared"
	"github.com/eshu-hq/eshu-parser/yaml/ansible"
)

func TestParseAnsibleParityAcrossValidUnquotedJinjaShellVaultAndMalformed(t *testing.T) {
	t.Parallel()

	t.Run("valid playbook matches ansible.Extract", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "playbooks")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "deploy.yml")
		body := `---
- hosts: app_servers
  vars:
    tomcat_version: "9.0.85"
    env_token: "{{ lookup('env', 'APP_SIGNING_TOKEN') }}"
    inline_secret: !vault |
      $ANSIBLE_VAULT;1.1;AES256
      313233343536SEEDHEXVALUE
  tasks:
    - name: Install Java
      apt:
        name: openjdk-17-jdk
        state: present
`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(path, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		want := ansible.Extract(path, []byte(body))
		gotEv, ok := payload["iac_runtime_evidence"].(shared.RuntimeEvidence)
		if !ok {
			t.Fatalf("iac_runtime_evidence missing or wrong type: %T", payload["iac_runtime_evidence"])
		}
		if len(gotEv.Values) != len(want.RuntimeEvidence.Values) {
			t.Fatalf("runtime values got=%+v want=%+v", gotEv.Values, want.RuntimeEvidence.Values)
		}
		gotVars, _ := payload["variables"].([]map[string]any)
		if len(gotVars) != len(want.Variables) {
			t.Fatalf("variables len got=%d want=%d (%#v)", len(gotVars), len(want.Variables), gotVars)
		}
		raw, _ := json.Marshal(payload)
		if strings.Contains(string(raw), "SEEDHEXVALUE") {
			t.Fatalf("vault ciphertext leaked in payload: %s", raw)
		}
	})

	t.Run("unquoted Jinja playbook preserves lookup extraction", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "playbooks")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "unquoted.yml")
		body := "---\n{% if enable_app %}\n- hosts: web\n  vars:\n    db_pass: {{ lookup('env', 'DB_PASS') }}\n    jdk_version: \"21.0.2\"\n{% endif %}\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(path, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		vars, _ := payload["variables"].([]map[string]any)
		found := false
		for _, row := range vars {
			if row["name"] == "secret_reference:env:DB_PASS" {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing secret_reference:env:DB_PASS in %#v", vars)
		}
	})

	t.Run("shell block with Jinja and tab heredoc is not corrupted by SanitizeTemplating", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "roles", "app", "tasks")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "main.yml")
		body := "---\n- hosts: web\n  tasks:\n    - name: Shell task\n      ansible.builtin.shell: |\n        {% if install_extra %}\n        apt-get install -y jq\n        {% endif %}\n        cat <<-EOF\n        \tapk add fake_heredoc_tab SEED_HEREDOC_TAB\n        \tEOF\n        yum install -y curl=7.88.1\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(path, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		gotDeps := map[string]bool{}
		for _, row := range payload["variables"].([]map[string]any) {
			if row["config_kind"] == "dependency" {
				gotDeps[row["name"].(string)] = true
			}
		}
		if !gotDeps["jq"] || !gotDeps["curl"] || gotDeps["fake_heredoc_tab"] {
			t.Fatalf("dependencies = %#v, want jq and curl without fake_heredoc_tab", gotDeps)
		}
		raw, _ := json.Marshal(payload)
		if strings.Contains(string(raw), "SEED_HEREDOC_TAB") {
			t.Fatalf("heredoc secret leaked: %s", raw)
		}
	})

	t.Run("whole-file vault short-circuits without YAML decode", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "group_vars")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "prod.yml")
		body := "$ANSIBLE_VAULT;1.1;AES256\n313233343536SEEDWHOLEFILEHEX\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(path, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		vars := payload["variables"].([]map[string]any)
		if len(vars) != 1 || vars[0]["provider"] != "ansible_vault" {
			t.Fatalf("variables = %#v, want single ansible_vault row", vars)
		}
		raw, _ := json.Marshal(payload)
		if strings.Contains(string(raw), "SEEDWHOLEFILEHEX") {
			t.Fatalf("whole-file vault ciphertext leaked: %s", raw)
		}
	})

	t.Run("malformed YAML at Ansible path yields unavailable evidence", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "roles", "app", "tasks")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "broken.yml")
		if err := os.WriteFile(path, []byte("tasks: [unclosed\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(path, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse() error = %v, want nil with unavailable evidence", err)
		}
		ev, ok := payload["iac_runtime_evidence"].(shared.RuntimeEvidence)
		if !ok || ev.State != "unavailable" {
			t.Fatalf("iac_runtime_evidence = %+v, want State=unavailable", ev)
		}
	})

	t.Run("templated non-Ansible Kubernetes manifest still sanitizes and parses", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "k8s")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "templated.yaml")
		body := "{% if enabled %}\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n\tname: web\nspec:\n\treplicas: {{ .Values.replicas }}\n{% endif %}\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(path, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		resources := payload["k8s_resources"].([]map[string]any)
		if len(resources) != 1 || resources[0]["name"] != "web" {
			t.Fatalf("k8s_resources = %#v, want single Deployment web", resources)
		}
	})
}

func TestParseKubernetesManifestWithTabsProducesZeroAnsibleArtifacts(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "k8s")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "deploy-tabs.yaml")
	source := buildRepresentativeKubernetesManifestWithTabs(16)
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	payload, err := Parse(path, false, shared.Options{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	resources, _ := payload["k8s_resources"].([]map[string]any)
	if len(resources) != 16 {
		t.Fatalf("k8s_resources = %d, want 16", len(resources))
	}
	if vars, _ := payload["variables"].([]map[string]any); len(vars) != 0 {
		t.Fatalf("variables = %#v, want empty", vars)
	}
	if _, present := payload["iac_runtime_evidence"]; present {
		t.Fatalf("unexpected iac_runtime_evidence on tab-bearing Kubernetes manifest: %#v", payload["iac_runtime_evidence"])
	}
}

func TestDecodeYAMLDocumentsTabAndTemplatingBehavior(t *testing.T) {
	t.Parallel()

	t.Run("valid tab-bearing ConfigMap preserves literal tab without sanitize re-decode", func(t *testing.T) {
		t.Parallel()
		source := []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: routes\ndata:\n  routes.tsv: \"service\tport\"\n")
		docs, _, _, handled, err := decodeYAMLDocuments(yamlBasePayload("k8s/configmap.yaml", false), "k8s/configmap.yaml", source, source, Options{})
		if err != nil {
			t.Fatalf("decodeYAMLDocuments() error = %v", err)
		}
		if handled {
			t.Fatal("decodeYAMLDocuments() handled = true, want false")
		}
		if len(docs) != 1 {
			t.Fatalf("len(docs) = %d, want 1", len(docs))
		}
		data := docs[0].(map[string]any)["data"].(map[string]any)
		if got, want := data["routes.tsv"], "service\tport"; got != want {
			t.Fatalf("data[routes.tsv] = %q, want %q (tab should not trigger SanitizeTemplating re-decode)", got, want)
		}
	})

	t.Run("valid manifest with quoted template string and literal tab skips sanitize re-decode", func(t *testing.T) {
		t.Parallel()
		source := []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: app-template\n  annotations:\n    template: \"{{ .Values.name }}\"\ndata:\n  routes.tsv: \"service\tport\"\n")
		docs, _, _, handled, err := decodeYAMLDocuments(yamlBasePayload("k8s/configmap.yaml", false), "k8s/configmap.yaml", source, source, Options{})
		if err != nil {
			t.Fatalf("decodeYAMLDocuments() error = %v", err)
		}
		if handled {
			t.Fatal("decodeYAMLDocuments() handled = true, want false")
		}
		data := docs[0].(map[string]any)["data"].(map[string]any)
		if got, want := data["routes.tsv"], "service\tport"; got != want {
			t.Fatalf("data[routes.tsv] = %q, want %q (quoted template + tab should not trigger re-decode)", got, want)
		}
	})

	t.Run("excluded path with valid literal tab preserves tab without sanitize re-decode", func(t *testing.T) {
		t.Parallel()
		source := []byte("apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\ncommonAnnotations:\n  note: \"team\tplatform\"\nresources:\n  - deploy.yaml\n")
		docs, _, _, handled, err := decodeYAMLDocuments(yamlBasePayload("k8s/kustomization.yaml", false), "k8s/kustomization.yaml", source, source, Options{})
		if err != nil {
			t.Fatalf("decodeYAMLDocuments() error = %v", err)
		}
		if handled {
			t.Fatal("decodeYAMLDocuments() handled = true, want false")
		}
		ann := docs[0].(map[string]any)["commonAnnotations"].(map[string]any)
		if got, want := ann["note"], "team\tplatform"; got != want {
			t.Fatalf("commonAnnotations[note] = %q, want %q", got, want)
		}
	})

	t.Run("illegal tab indentation falls back to SanitizeTemplating on non-Ansible and excluded paths", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "k8s")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		deployPath := filepath.Join(dir, "tab-indented.yaml")
		deployBody := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n\tname: tab-web\n"
		if err := os.WriteFile(deployPath, []byte(deployBody), 0o600); err != nil {
			t.Fatal(err)
		}
		payload, err := Parse(deployPath, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse(tab-indented.yaml) error = %v", err)
		}
		resources := payload["k8s_resources"].([]map[string]any)
		if len(resources) != 1 || resources[0]["name"] != "tab-web" {
			t.Fatalf("k8s_resources = %#v, want single Deployment tab-web", resources)
		}

		kustPath := filepath.Join(dir, "kustomization.yaml")
		kustBody := "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nresources:\n\t- deploy.yaml\n"
		if err := os.WriteFile(kustPath, []byte(kustBody), 0o600); err != nil {
			t.Fatal(err)
		}
		kustPayload, err := Parse(kustPath, false, shared.Options{})
		if err != nil {
			t.Fatalf("Parse(kustomization.yaml) error = %v", err)
		}
		overlays := kustPayload["kustomize_overlays"].([]map[string]any)
		if len(overlays) != 1 {
			t.Fatalf("kustomize_overlays = %#v, want 1 overlay", overlays)
		}
	})

	t.Run("unquoted Go-template value in non-Ansible manifest still sanitizes to placeholder", func(t *testing.T) {
		t.Parallel()
		source := []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: {{ .Values.replicas }}\n")
		docs, _, _, handled, err := decodeYAMLDocuments(yamlBasePayload("k8s/deploy.yaml", false), "k8s/deploy.yaml", source, source, Options{})
		if err != nil {
			t.Fatalf("decodeYAMLDocuments() error = %v", err)
		}
		if handled {
			t.Fatal("decodeYAMLDocuments() handled = true, want false")
		}
		spec := docs[0].(map[string]any)["spec"].(map[string]any)
		if got, want := spec["replicas"], "__ESHU_JINJA_EXPR__"; got != want {
			t.Fatalf("spec[replicas] = %#v, want %q", got, want)
		}
	})
}
