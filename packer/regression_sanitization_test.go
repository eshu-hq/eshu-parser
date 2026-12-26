// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package packer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestPackerShellSanitizationBypasses(t *testing.T) {
	t.Parallel()

	shellCommands := []string{
		`yum install -y jq {# comment token=SEED_PKR_JINJA_COMMENT #}`,
		`{% if install_extra %}apt-get install -y ca-certificates{% endif %}`,
		`echo $'it\'s ok' # secret=SEED_PKR_ANSIC_COMMENT && yum install -y evil_ansic`,
		`$(printf '%s' '\') && yum install -y wget`,
		"yum install -y \\\n  unzip=6.0 \\\n  tar=1.34",
		"cat <<EOF\nyum install -y fake_heredoc_plain SEED_PKR_HEREDOC_PLAIN\nEOF\ncat <<'EOF'\napt-get install -y fake_heredoc_quoted SEED_PKR_HEREDOC_QUOTED\nEOF\ncat <<-EOF\n\tapk add fake_heredoc_tab SEED_PKR_HEREDOC_TAB\n\tEOF",
		`(cd /tmp && yum install -y curl=7.88.1)`,
		`yum install -y git 2>&1`,
		`apt-get install -y gnupg 1>&2`,
		`apk add tzdata 2>/dev/null`,
		`bash -c "yum install -y nano # needed for AKIAIOSFODNN7EXAMPLE my_key=12345"`,
		`sh -c 'apt-get install -y less # token=AKIAIOSFODNN7EXAMPLE secret_val=67890'`,
	}

	assertShellResults := func(t *testing.T, label string, vars []map[string]any, full any) {
		t.Helper()
		gotDeps := map[string]string{}
		for _, row := range vars {
			if row["config_kind"] == "dependency" {
				gotDeps[row["name"].(string)] = row["value"].(string)
			}
		}
		wantDeps := map[string]string{
			"jq":              "",
			"ca-certificates": "",
			"wget":            "",
			"unzip":           "6.0",
			"tar":             "1.34",
			"curl":            "7.88.1",
			"git":             "",
			"gnupg":           "",
			"tzdata":          "",
			"nano":            "",
			"less":            "",
		}
		if len(gotDeps) != len(wantDeps) {
			t.Fatalf("%s dependencies = %#v, want %#v", label, gotDeps, wantDeps)
		}
		for name, wantVer := range wantDeps {
			if gotVer, ok := gotDeps[name]; !ok || gotVer != wantVer {
				t.Errorf("%s dependency %q = %q (ok=%v), want %q", label, name, gotVer, ok, wantVer)
			}
		}
		raw, _ := json.Marshal(full)
		out := string(raw)
		for _, forbidden := range []string{
			"SEED_PKR_JINJA_COMMENT",
			"SEED_PKR_ANSIC_COMMENT",
			"evil_ansic",
			"fake_heredoc_plain",
			"SEED_PKR_HEREDOC_PLAIN",
			"fake_heredoc_quoted",
			"SEED_PKR_HEREDOC_QUOTED",
			"fake_heredoc_tab",
			"SEED_PKR_HEREDOC_TAB",
			"needed",
			"AKIAIOSFODNN7EXAMPLE",
			"my_key",
			"12345",
			"secret_val",
			"67890",
		} {
			if strings.Contains(out, forbidden) {
				t.Fatalf("%s leaked forbidden token %q: %s", label, forbidden, out)
			}
		}
	}

	// Packer JSON
	doc := map[string]any{
		"builders": []any{map[string]any{"type": "amazon-ebs"}},
		"provisioners": []any{
			map[string]any{
				"type":   "shell",
				"inline": toAnySlice(shellCommands),
			},
		},
	}
	jsonSrcBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jsonRes := ParseJSON("packer/bypass.pkr.json", doc, jsonSrcBytes)
	assertShellResults(t, "Packer JSON", jsonRes.Variables, jsonRes)

	// Packer HCL
	var hclInline strings.Builder
	for i, cmd := range shellCommands {
		if i > 0 {
			hclInline.WriteString(",\n")
		}
		b, _ := json.Marshal(cmd)
		hclInline.WriteString("      ")
		hclInline.Write(b)
	}
	hclSrc := "build {\n  provisioner \"shell\" {\n    inline = [\n" + hclInline.String() + "\n    ]\n  }\n}\n"
	p := hclparse.NewParser()
	hclFile, diags := p.ParseHCL([]byte(hclSrc), "packer/bypass.pkr.hcl")
	if diags.HasErrors() {
		t.Fatalf("ParseHCL() diags = %s", diags.Error())
	}
	hclRes := ParseHCL("packer/bypass.pkr.hcl", hclFile.Body.(*hclsyntax.Body), []byte(hclSrc))
	assertShellResults(t, "Packer HCL", hclRes.Variables, hclRes)
}

func toAnySlice(items []string) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

func TestPackerHCLEscapedStringsAndInterpolatedSecretSuppression(t *testing.T) {
	t.Parallel()

	hclSrc := `variable "tomcat_version" {
  type    = string
  default = "9.0.85"
}
variable "python_version" {
  type    = string
  default = "3.11.7"
}
variable "pkg" {
  type    = string
  default = "curl"
}
variable "pkg_override" {
  type    = string
  default = ""
}
locals {
  secret_local = "SEED_PKR_LOCAL_INTERP_LEAK"
}
source "amazon-ebs" "app" {
  region     = "us-east-1"
  source_ami = "ami-${ssm("/prod/ami")}"
  ami_name   = "app-${vault("secret/data/ami", "tag")}"
}
build {
  provisioner "shell" {
    inline = [
      "curl -fsSL https://archive.apache.org/dist/tomcat/tomcat-9/v$${var.tomcat_version}/bin/apache-tomcat-${var.tomcat_version}.tar.gz\n# python3=3.11.7\n# AKIAIOSFODNN7EXAMPLE",
      "bash -c \"yum install -y jq python3=${var.python_version} ${var.pkg}\"",
      "yum install -y ${var.pkg} openssh-clients\n# python3=3.11.7\n# AKIAIOSFODNN7EXAMPLE",
      <<-EOF
        yum install -y tar
        curl -fsSL https://example.com/tomcat-$${escaped}/apache-tomcat-${var.tomcat_version}.tar.gz
        # python3=3.11.7
        # AKIAIOSFODNN7EXAMPLE
      EOF
      ,
      "apt-get install -y ${var.pkg_override != "" ? var.pkg_override : "SEED_PKR_COND_LEAK"} ${local.secret_local} wget"
    ]
  }
}
`
	p := hclparse.NewParser()
	file, diags := p.ParseHCL([]byte(hclSrc), "packer/f3.pkr.hcl")
	if diags.HasErrors() {
		t.Fatalf("ParseHCL() diags = %s", diags.Error())
	}
	res := ParseHCL("packer/f3.pkr.hcl", file.Body.(*hclsyntax.Body), []byte(hclSrc))

	for _, row := range res.Variables {
		if row["config_kind"] == "packer_source" {
			if row["source_ami"] != nil {
				t.Errorf("interpolated ssm() source_ami not suppressed: %#v", row)
			}
			if row["ami_name"] != nil {
				t.Errorf("interpolated vault() ami_name not suppressed: %#v", row)
			}
		}
	}

	gotDeps := map[string]string{}
	for _, row := range res.Variables {
		if row["config_kind"] == "dependency" {
			gotDeps[row["name"].(string)] = row["value"].(string)
		}
	}
	wantDeps := map[string]string{
		"apache-tomcat":   "9.0.85",
		"jq":              "",
		"python3":         "3.11.7",
		"openssh-clients": "",
		"tar":             "",
		"wget":            "",
	}
	if _, leaked := gotDeps["curl"]; leaked {
		t.Fatalf("un-allowlisted var.pkg default ('curl') leaked into deps: %#v", gotDeps)
	}
	// Check python=3.11.7 from the commented line did NOT emit as a python dependency or runtime.
	if _, leaked := gotDeps["AKIAIOSFODNN7EXAMPLE"]; leaked {
		t.Fatalf("commented secret leaked into deps: %#v", gotDeps)
	}
	for name, wantVer := range wantDeps {
		if gotVer, ok := gotDeps[name]; !ok || gotVer != wantVer {
			t.Errorf("dependency %q = %q (ok=%v), want %q (all=%#v)", name, gotVer, ok, wantVer, gotDeps)
		}
	}
	for _, rt := range res.RuntimeEvidence.Values {
		if rt.Runtime == "python" && rt.Line > 20 {
			// Line 7 is variable "python_version" default = "3.11.7" (packer_vars);
			// line > 20 would mean the commented # python3=3.11.7 in inline leaked!
			// Line 29 has explicit python3=${var.python_version}.
			if rt.Line != 29 {
				t.Errorf("unexpected python runtime at line %d: %+v", rt.Line, rt)
			}
		}
	}

	rawOut, _ := json.Marshal(res)
	outStr := string(rawOut)
	for _, forbidden := range []string{"AKIAIOSFODNN7EXAMPLE", "SEED_PKR_COND_LEAK", "SEED_PKR_LOCAL_INTERP_LEAK"} {
		if strings.Contains(outStr, forbidden) {
			t.Fatalf("Packer HCL leaked forbidden %q: %s", forbidden, outStr)
		}
	}
}

func TestIsRuntimeJSONPath(t *testing.T) {
	t.Parallel()

	for _, wantTrue := range []string{
		"packer/legacy.json",
		"packer/app.pkr.json",
		"deploy/custom.pkr.json",
		"infra/packer/build.json",
	} {
		if !IsRuntimeJSONPath(wantTrue) {
			t.Errorf("IsRuntimeJSONPath(%q) = false, want true", wantTrue)
		}
	}
	for _, wantFalse := range []string{
		"packer/package.json",
		"packer/package-lock.json",
		"packer/composer.json",
		"packer/tsconfig.json",
		"packer/tsconfig.base.json",
		"packer/variables.tfvars.json",
		"infra/packer.json",
		"app/config.json",
	} {
		if IsRuntimeJSONPath(wantFalse) {
			t.Errorf("IsRuntimeJSONPath(%q) = true, want false", wantFalse)
		}
	}
}
