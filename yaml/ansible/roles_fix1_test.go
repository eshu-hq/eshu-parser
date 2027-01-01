// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package ansible

import (
	"strings"
	"testing"
)

func TestExtractAnsibleVaultCiphertextNeverLeaksIntoRefs(t *testing.T) {
	t.Parallel()

	playbook := `---
- name: Vaulted refs must be skipped
  hosts: all
  roles:
    - !vault |
      $ANSIBLE_VAULT;1.1;AES256
      3631323334353637383930
    - role: vaulted_src_role
      src: !vault |
        $ANSIBLE_VAULT;1.1;AES256
        616263646566
    - role: !vault |
        $ANSIBLE_VAULT;1.1;AES256
        deadbeef
      src: https://github.com/acme/should-be-skipped.git
    - "$ANSIBLE_VAULT;1.1;AES256\n31323334"
    - safe_role
  tasks:
    - name: Vaulted include_role scalar
      include_role: !vault |
        $ANSIBLE_VAULT;1.1;AES256
        cafe0102
    - name: Vaulted include_role mapping
      ansible.builtin.include_role:
        name: !vault |
          $ANSIBLE_VAULT;1.1;AES256
          beef0304
    - name: Raw header include_role
      include_role:
        name: "$ANSIBLE_VAULT;1.1;AES256\n99887766"
- import_playbook: !vault |
    $ANSIBLE_VAULT;1.1;AES256
    55667788
- import_playbook: "$ANSIBLE_VAULT;1.1;AES256\n11223344"
- import_playbook: common/safe.yml
`
	res := Extract("playbooks/vaulted.yml", []byte(playbook))
	if !res.Handled || res.IsVault {
		t.Fatalf("Handled=%v IsVault=%v, want true/false", res.Handled, res.IsVault)
	}
	for _, row := range res.RoleReferences {
		for k, v := range row {
			if s, ok := v.(string); ok {
				if strings.Contains(s, "ANSIBLE_VAULT") || strings.Contains(s, "36313233") || strings.Contains(s, "61626364") || strings.Contains(s, "deadbeef") || strings.Contains(s, "cafe0102") || strings.Contains(s, "beef0304") {
					t.Fatalf("vault ciphertext leaked into RoleReferences[%s] = %q", k, s)
				}
			}
		}
	}
	for _, row := range res.PlaybookImports {
		for k, v := range row {
			if s, ok := v.(string); ok {
				if strings.Contains(s, "ANSIBLE_VAULT") || strings.Contains(s, "55667788") || strings.Contains(s, "11223344") {
					t.Fatalf("vault ciphertext leaked into PlaybookImports[%s] = %q", k, s)
				}
			}
		}
	}
	if len(res.PlaybookImports) != 1 || res.PlaybookImports[0]["import_playbook"] != "common/safe.yml" {
		t.Fatalf("PlaybookImports = %#v, want only common/safe.yml", res.PlaybookImports)
	}
	// vaulted_src_role has safe role name (vaulted src ignored, falls back to role name) + safe_role.
	if len(res.RoleReferences) != 2 {
		t.Fatalf("RoleReferences = %#v, want 2 safe entries", res.RoleReferences)
	}
}

func TestExtractAnsibleStripsURLUserinfoAndPreservesSCP(t *testing.T) {
	t.Parallel()

	playbook := `---
- name: URL userinfo sanitization
  hosts: all
  roles:
    - role: cred_role
      src: https://user:tok@github.com/org/repo.git
    - role: gitplus_role
      src: git+https://x-token:ghs_secret@github.com/org/role.git
    - role: scp_role
      src: git@github.com:org/repo.git
    - https://alice:pass123@github.com/org/direct.git
`
	res := Extract("playbooks/urls.yml", []byte(playbook))
	if len(res.RoleReferences) != 4 {
		t.Fatalf("len(RoleReferences) = %d, want 4: %#v", len(res.RoleReferences), res.RoleReferences)
	}
	if res.RoleReferences[0]["source_ref"] != "https://github.com/org/repo.git" || res.RoleReferences[0]["src"] != "https://github.com/org/repo.git" {
		t.Errorf("row[0] = %#v, want stripped https URL", res.RoleReferences[0])
	}
	if res.RoleReferences[1]["source_ref"] != "git+https://github.com/org/role.git" {
		t.Errorf("row[1] = %#v, want stripped git+https URL", res.RoleReferences[1])
	}
	if res.RoleReferences[2]["source_ref"] != "git@github.com:org/repo.git" {
		t.Errorf("row[2] = %#v, want scp URL preserved intact", res.RoleReferences[2])
	}
	if res.RoleReferences[3]["name"] != "https://github.com/org/direct.git" || res.RoleReferences[3]["source_ref"] != "https://github.com/org/direct.git" {
		t.Errorf("row[3] = %#v, want stripped URL in both name and source_ref", res.RoleReferences[3])
	}
}

func TestExtractAnsibleParityBuiltinKeyAndSrcOnlySkipped(t *testing.T) {
	t.Parallel()

	playbook := `---
- name: Parity checks
  hosts: all
  roles:
    - src: https://github.com/acme/orphan-src-only.git
    - role: named_role
      src: https://github.com/acme/named-role.git
  tasks:
    - name: Builtin include_role
      ansible.builtin.include_role:
        name: monitoring
    - name: Builtin import_role
      ansible.builtin.import_role:
        name: hardening
`
	res := Extract("playbooks/parity.yml", []byte(playbook))
	if len(res.RoleReferences) != 3 {
		t.Fatalf("len(RoleReferences) = %d, want 3 (src-only skipped): %#v", len(res.RoleReferences), res.RoleReferences)
	}
	if res.RoleReferences[0]["role_name"] != "named_role" {
		t.Errorf("row[0] = %#v, want named_role", res.RoleReferences[0])
	}
	if res.RoleReferences[1]["reference_key"] != "ansible.builtin.include_role" {
		t.Errorf("row[1] reference_key = %#v, want ansible.builtin.include_role", res.RoleReferences[1]["reference_key"])
	}
	if res.RoleReferences[2]["reference_key"] != "ansible.builtin.import_role" {
		t.Errorf("row[2] reference_key = %#v, want ansible.builtin.import_role", res.RoleReferences[2]["reference_key"])
	}
}
