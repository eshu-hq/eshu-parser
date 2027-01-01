// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package ansible

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-parser/shared"
	yamlv3 "gopkg.in/yaml.v3"
)

type roleRefCollector struct {
	sourceClass     string
	roleRefs        []map[string]any
	playbookImports []map[string]any
	seenRoleKeys    map[string]struct{}
	seenImports     map[string]struct{}
}

func newRoleRefCollector(sourceClass string) *roleRefCollector {
	return &roleRefCollector{
		sourceClass:  sourceClass,
		seenRoleKeys: map[string]struct{}{},
		seenImports:  map[string]struct{}{},
	}
}

// classifySourceClass classifies one Ansible file into "playbook", "role", or
// "vars_or_inventory" matching the relationship consumer contract.
func classifySourceClass(path string) string {
	lower := strings.ToLower(filepath.ToSlash(path))
	switch {
	case strings.Contains(lower, "/inventories/"),
		strings.Contains(lower, "/inventory/"),
		strings.HasPrefix(lower, "inventories/"),
		strings.HasPrefix(lower, "inventory/"),
		strings.Contains(lower, "/group_vars/"),
		strings.Contains(lower, "/host_vars/"),
		strings.HasPrefix(lower, "group_vars/"),
		strings.HasPrefix(lower, "host_vars/"):
		return "vars_or_inventory"
	case strings.Contains(lower, "/roles/"), strings.HasPrefix(lower, "roles/"):
		return "role"
	default:
		return "playbook"
	}
}

func extractAnsibleRoleStructure(path string, nodes []*yamlv3.Node) (
	sourceClass string,
	roleRefs []map[string]any,
	playbookImports []map[string]any,
) {
	sourceClass = classifySourceClass(path)
	c := newRoleRefCollector(sourceClass)
	for _, root := range nodes {
		if root == nil {
			continue
		}
		switch sourceClass {
		case "playbook":
			c.walkPlaybookRoot(root)
		case "role":
			c.walkRoleRoot(root)
		case "vars_or_inventory":
			c.walkVarsOrInventoryRoot(root)
		}
	}
	sortAnsibleRefRows(c.roleRefs)
	sortAnsibleRefRows(c.playbookImports)
	return sourceClass, c.roleRefs, c.playbookImports
}

func (c *roleRefCollector) addRoleRef(refKey, roleName, sourceRef string, line int) {
	roleName = strings.TrimSpace(roleName)
	sourceRef = strings.TrimSpace(sourceRef)
	if isVaultScalarValue(roleName) || isVaultScalarValue(sourceRef) {
		return
	}
	roleName = shared.StripURLUserinfo(roleName)
	sourceRef = shared.StripURLUserinfo(sourceRef)
	if sourceRef == "" {
		sourceRef = roleName
	}
	if sourceRef == "" {
		return
	}
	if c.sourceClass == "vars_or_inventory" && !isExplicitGitRoleRef(sourceRef) {
		return
	}
	dedupeKey := refKey + "|" + roleName + "|" + sourceRef
	if _, exists := c.seenRoleKeys[dedupeKey]; exists {
		return
	}
	c.seenRoleKeys[dedupeKey] = struct{}{}
	name := roleName
	if name == "" {
		name = sourceRef
	}
	if line <= 0 {
		line = 1
	}
	row := map[string]any{
		"name":          name,
		"line_number":   line,
		"reference_key": refKey,
		"role_name":     roleName,
		"source_ref":    sourceRef,
		"lang":          "yaml",
	}
	if sourceRef != roleName {
		row["src"] = sourceRef
	}
	c.roleRefs = append(c.roleRefs, row)
}

func (c *roleRefCollector) addPlaybookImport(target string, line int) {
	if c.sourceClass == "vars_or_inventory" {
		return
	}
	target = strings.TrimSpace(target)
	if target == "" || isVaultScalarValue(target) {
		return
	}
	target = shared.StripURLUserinfo(target)
	if _, exists := c.seenImports[target]; exists {
		return
	}
	c.seenImports[target] = struct{}{}
	if line <= 0 {
		line = 1
	}
	c.playbookImports = append(c.playbookImports, map[string]any{
		"name":            target,
		"line_number":     line,
		"import_playbook": target,
		"source_ref":      target,
		"lang":            "yaml",
	})
}

func (c *roleRefCollector) walkPlaybookRoot(root *yamlv3.Node) {
	switch root.Kind {
	case yamlv3.SequenceNode:
		for _, item := range root.Content {
			c.walkPlayMapping(item)
		}
	case yamlv3.MappingNode:
		c.walkPlayMapping(root)
	}
}

func (c *roleRefCollector) walkPlayMapping(play *yamlv3.Node) {
	if play == nil || play.Kind != yamlv3.MappingNode {
		return
	}
	keys := mappingKeys(play)
	for _, importKey := range []string{"import_playbook", "ansible.builtin.import_playbook"} {
		if node, ok := keys[importKey]; ok {
			c.collectPlaybookImportNode(node)
		}
	}
	if rolesNode, ok := keys["roles"]; ok {
		c.collectRoleListNode(rolesNode, "roles")
	}
	for _, taskKey := range []string{"tasks", "pre_tasks", "post_tasks", "handlers"} {
		if taskList, ok := keys[taskKey]; ok {
			c.walkTaskSequence(taskList)
		}
	}
}

func (c *roleRefCollector) walkRoleRoot(root *yamlv3.Node) {
	switch root.Kind {
	case yamlv3.MappingNode:
		keys := mappingKeys(root)
		if depsNode, ok := keys["dependencies"]; ok {
			c.collectRoleListNode(depsNode, "dependencies")
		}
		if rolesNode, ok := keys["roles"]; ok {
			c.collectRoleListNode(rolesNode, "roles")
		}
	case yamlv3.SequenceNode:
		c.walkTaskSequence(root)
	}
}

func (c *roleRefCollector) walkVarsOrInventoryRoot(root *yamlv3.Node) {
	if root == nil || root.Kind != yamlv3.MappingNode {
		return
	}
	keys := mappingKeys(root)
	if rolesNode, ok := keys["ansible_roles"]; ok {
		c.collectRoleListNode(rolesNode, "ansible_roles")
	}
	if allNode, ok := keys["all"]; ok && allNode.Kind == yamlv3.MappingNode {
		allKeys := mappingKeys(allNode)
		if varsNode, ok := allKeys["vars"]; ok && varsNode.Kind == yamlv3.MappingNode {
			varsKeys := mappingKeys(varsNode)
			if rolesNode, ok := varsKeys["ansible_roles"]; ok {
				c.collectRoleListNode(rolesNode, "ansible_roles")
			}
		}
	}
}

func (c *roleRefCollector) collectPlaybookImportNode(node *yamlv3.Node) {
	if node == nil {
		return
	}
	switch node.Kind {
	case yamlv3.ScalarNode:
		if val := safeStringScalarValue(node); val != "" {
			c.addPlaybookImport(val, node.Line)
		}
	case yamlv3.SequenceNode:
		for _, item := range node.Content {
			if val := safeStringScalarValue(item); val != "" {
				c.addPlaybookImport(val, item.Line)
			}
		}
	}
}

func (c *roleRefCollector) collectRoleListNode(node *yamlv3.Node, refKey string) {
	if node == nil || node.Kind != yamlv3.SequenceNode {
		return
	}
	for _, item := range node.Content {
		if item == nil {
			continue
		}
		switch item.Kind {
		case yamlv3.ScalarNode:
			if roleName := safeStringScalarValue(item); roleName != "" {
				c.addRoleRef(refKey, roleName, roleName, item.Line)
			}
		case yamlv3.MappingNode:
			itemKeys := mappingKeys(item)
			roleName := firstScalarValue(itemKeys["role"], itemKeys["name"])
			if roleName == "" {
				continue
			}
			src := firstScalarValue(itemKeys["src"])
			line := item.Line
			if srcNode := itemKeys["src"]; srcNode != nil && srcNode.Line > 0 && src != "" {
				line = srcNode.Line
			} else if roleNode := itemKeys["role"]; roleNode != nil && roleNode.Line > 0 {
				line = roleNode.Line
			} else if nameNode := itemKeys["name"]; nameNode != nil && nameNode.Line > 0 {
				line = nameNode.Line
			}
			sourceRef := src
			if sourceRef == "" {
				sourceRef = roleName
			}
			c.addRoleRef(refKey, roleName, sourceRef, line)
		}
	}
}

func (c *roleRefCollector) walkTaskSequence(node *yamlv3.Node) {
	if node == nil || node.Kind != yamlv3.SequenceNode {
		return
	}
	for _, item := range node.Content {
		if item == nil || item.Kind != yamlv3.MappingNode {
			continue
		}
		keys := mappingKeys(item)
		for _, modKey := range []string{
			"include_role", "ansible.builtin.include_role",
			"import_role", "ansible.builtin.import_role",
		} {
			modNode, ok := keys[modKey]
			if !ok || modNode == nil {
				continue
			}
			switch modNode.Kind {
			case yamlv3.ScalarNode:
				if roleName := safeStringScalarValue(modNode); roleName != "" {
					c.addRoleRef(modKey, roleName, roleName, modNode.Line)
				}
			case yamlv3.MappingNode:
				modKeys := mappingKeys(modNode)
				roleName := firstScalarValue(modKeys["name"], modKeys["role"])
				if roleName == "" {
					continue
				}
				line := modNode.Line
				if nameNode := modKeys["name"]; nameNode != nil && nameNode.Line > 0 {
					line = nameNode.Line
				} else if roleNode := modKeys["role"]; roleNode != nil && roleNode.Line > 0 {
					line = roleNode.Line
				}
				c.addRoleRef(modKey, roleName, roleName, line)
			}
		}
		for _, nestedKey := range []string{"block", "rescue", "always"} {
			if nested, ok := keys[nestedKey]; ok {
				c.walkTaskSequence(nested)
			}
		}
	}
}

func firstScalarValue(nodes ...*yamlv3.Node) string {
	for _, node := range nodes {
		if v := safeStringScalarValue(node); v != "" {
			return v
		}
	}
	return ""
}

func safeStringScalarValue(node *yamlv3.Node) string {
	if node == nil || node.Kind != yamlv3.ScalarNode {
		return ""
	}
	if isInlineVaultNode(node) || node.ShortTag() != "!!str" {
		return ""
	}
	val := strings.TrimSpace(node.Value)
	if isVaultScalarValue(val) {
		return ""
	}
	return val
}

func isVaultScalarValue(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), ansibleVaultHeader)
}

func isExplicitGitRoleRef(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lower, "git+") ||
		strings.Contains(lower, "github.com/") ||
		strings.Contains(lower, "gitlab.com/") ||
		strings.HasPrefix(lower, "git@")
}

func sortAnsibleRefRows(rows []map[string]any) {
	sort.SliceStable(rows, func(i, j int) bool {
		li, _ := rows[i]["line_number"].(int)
		lj, _ := rows[j]["line_number"].(int)
		if li != lj {
			return li < lj
		}
		ni, _ := rows[i]["name"].(string)
		nj, _ := rows[j]["name"].(string)
		if ni != nj {
			return ni < nj
		}
		si, _ := rows[i]["source_ref"].(string)
		sj, _ := rows[j]["source_ref"].(string)
		return si < sj
	})
}
