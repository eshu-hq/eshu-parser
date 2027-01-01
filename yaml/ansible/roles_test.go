// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package ansible

import (
	"reflect"
	"testing"
)

func TestExtractAnsiblePlaybookRoleAndTaskReferences(t *testing.T) {
	t.Parallel()

	playbook := `---
- name: Configure platform
  hosts: platform
  roles:
    - nginx
    - role: base
      src: https://github.com/acme/ansible-shared-roles.git
  tasks:
    - name: Include monitoring
      ansible.builtin.include_role:
        name: monitoring
    - block:
        - name: Import hardening
          import_role:
            name: hardening
- import_playbook: common/bootstrap.yml
`
	res := Extract("playbooks/site.yml", []byte(playbook))
	if !res.Handled || res.IsVault {
		t.Fatalf("Handled=%v IsVault=%v, want true/false", res.Handled, res.IsVault)
	}
	if res.SourceClass != "playbook" {
		t.Fatalf("SourceClass = %q, want playbook", res.SourceClass)
	}
	if len(res.RoleReferences) != 4 {
		t.Fatalf("len(RoleReferences) = %d, want 4: %#v", len(res.RoleReferences), res.RoleReferences)
	}
	if res.RoleReferences[0]["role_name"] != "nginx" || res.RoleReferences[0]["source_ref"] != "nginx" || res.RoleReferences[0]["line_number"] != 5 {
		t.Errorf("ref[0] = %#v", res.RoleReferences[0])
	}
	if res.RoleReferences[1]["role_name"] != "base" || res.RoleReferences[1]["source_ref"] != "https://github.com/acme/ansible-shared-roles.git" || res.RoleReferences[1]["line_number"] != 7 {
		t.Errorf("ref[1] = %#v", res.RoleReferences[1])
	}
	if res.RoleReferences[2]["role_name"] != "monitoring" || res.RoleReferences[2]["reference_key"] != "ansible.builtin.include_role" {
		t.Errorf("ref[2] = %#v", res.RoleReferences[2])
	}
	if res.RoleReferences[3]["role_name"] != "hardening" || res.RoleReferences[3]["reference_key"] != "import_role" {
		t.Errorf("ref[3] = %#v", res.RoleReferences[3])
	}
	if len(res.PlaybookImports) != 1 || res.PlaybookImports[0]["import_playbook"] != "common/bootstrap.yml" || res.PlaybookImports[0]["line_number"] != 16 {
		t.Fatalf("PlaybookImports = %#v", res.PlaybookImports)
	}

	// Determinism
	again := Extract("playbooks/site.yml", []byte(playbook))
	if !reflect.DeepEqual(res.RoleReferences, again.RoleReferences) || !reflect.DeepEqual(res.PlaybookImports, again.PlaybookImports) {
		t.Fatalf("Extract is non-deterministic")
	}
}

func TestExtractAnsibleRoleMetaAndVarsInventoryFiltering(t *testing.T) {
	t.Parallel()

	roleMeta := `dependencies:
  - role: common
    src: https://github.com/acme/common-role.git
  - logging
`
	metaRes := Extract("roles/base/meta/main.yml", []byte(roleMeta))
	if !metaRes.Handled || metaRes.SourceClass != "role" {
		t.Fatalf("metaRes Handled=%v SourceClass=%q", metaRes.Handled, metaRes.SourceClass)
	}
	if len(metaRes.RoleReferences) != 2 {
		t.Fatalf("meta RoleReferences = %#v, want 2", metaRes.RoleReferences)
	}
	if metaRes.RoleReferences[0]["reference_key"] != "dependencies" || metaRes.RoleReferences[0]["source_ref"] != "https://github.com/acme/common-role.git" {
		t.Errorf("meta ref[0] = %#v", metaRes.RoleReferences[0])
	}

	// Vars/inventory must ONLY emit explicit git refs and NEVER emit import_playbook.
	varsYAML := `import_playbook: should-be-ignored.yml
ansible_roles:
  - plain-role-name
  - git+https://github.com/acme/git-role.git
all:
  vars:
    ansible_roles:
      - role: web
        src: git@gitlab.com:acme/web-role.git
      - another-plain-name
`
	varsRes := Extract("group_vars/all.yml", []byte(varsYAML))
	if !varsRes.Handled || varsRes.SourceClass != "vars_or_inventory" {
		t.Fatalf("varsRes Handled=%v SourceClass=%q", varsRes.Handled, varsRes.SourceClass)
	}
	if len(varsRes.PlaybookImports) != 0 {
		t.Fatalf("vars PlaybookImports = %#v, want empty", varsRes.PlaybookImports)
	}
	if len(varsRes.RoleReferences) != 2 {
		t.Fatalf("vars RoleReferences = %#v, want 2 explicit git refs only", varsRes.RoleReferences)
	}
}

func TestExtractAnsibleVaultSetsVaultFlagAndZeroRoleRefs(t *testing.T) {
	t.Parallel()

	vault := "$ANSIBLE_VAULT;1.1;AES256\n3631323334353637383930\n"
	res := Extract("group_vars/prod.yml", []byte(vault))
	if !res.Handled || !res.IsVault {
		t.Fatalf("Handled=%v IsVault=%v, want true/true", res.Handled, res.IsVault)
	}
	if res.Metadata["is_vault"] != true {
		t.Fatalf("Metadata = %#v, want is_vault=true", res.Metadata)
	}
	if len(res.RoleReferences) != 0 || len(res.PlaybookImports) != 0 {
		t.Fatalf("vault emitted role/playbook refs: %#v / %#v", res.RoleReferences, res.PlaybookImports)
	}
}
