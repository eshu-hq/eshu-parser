// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package sql

import (
	"testing"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestParseBigQueryHyphenatedBacktickThreePart(t *testing.T) {
	t.Parallel()

	t.Run("single-backtick hyphenated table", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "bq_single_hyphen.sql",
			"CREATE OR REPLACE VIEW `proj-1.dataset_1.my-view` AS\n"+
				"SELECT * FROM `proj-1.dataset_1.my-table`;\n",
		)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_views", "proj-1.dataset_1.my-view")
		assertSQLBucketStringSlice(t, got, "sql_views", "proj-1.dataset_1.my-view", "source_tables",
			[]string{"proj-1.dataset_1.my-table"})
		assertSQLRelationshipExists(t, got, "READS_FROM", "proj-1.dataset_1.my-view", "proj-1.dataset_1.my-table")
	})

	t.Run("per-segment backtick hyphenated schema and table", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "bq_per_segment_hyphen.sql",
			"CREATE OR REPLACE VIEW `proj-1`.`my-ds`.`my-view` AS\n"+
				"SELECT * FROM `proj-1`.`my-ds`.`my-table`;\n",
		)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_views", "proj-1.my-ds.my-view")
		assertSQLBucketStringSlice(t, got, "sql_views", "proj-1.my-ds.my-view", "source_tables",
			[]string{"proj-1.my-ds.my-table"})
		assertSQLRelationshipExists(t, got, "READS_FROM", "proj-1.my-ds.my-view", "proj-1.my-ds.my-table")
	})

	t.Run("mixed unquoted prefix with backtick-quoted leaf", func(t *testing.T) {
		t.Parallel()

		got, start := expandDottedIdentifier([]byte("db.sch.`tbl`"), 8, 11, []string{"tbl"})
		if got != "db.sch.tbl" || start != 0 {
			t.Fatalf("expandDottedIdentifier(db.sch.`tbl`) = (%q, %d), want (%q, 0)", got, start, "db.sch.tbl")
		}
	})

	t.Run("unquoted middle segment between backticked qualifiers", func(t *testing.T) {
		t.Parallel()

		src := []byte("`a`.db.`b`")
		if name, openPos, closePos, ok := expandEnclosingBacktickName(src, 4, 6); ok {
			t.Fatalf("expandEnclosingBacktickName(`a`.db.`b`) = (%q, %d, %d, true), want ok=false", name, openPos, closePos)
		}
		got, start := expandDottedIdentifier(src, 4, 6, []string{"db"})
		if got != "a.db.b" || start != 0 {
			t.Fatalf("expandDottedIdentifier(`a`.db.`b`) = (%q, %d), want (%q, 0)", got, start, "a.db.b")
		}
	})

	t.Run("rejects SQL operator inside backtick scan", func(t *testing.T) {
		t.Parallel()

		if name, openPos, closePos, ok := expandEnclosingBacktickName("`a+b.foo`", 5, 8); ok {
			t.Fatalf("expandEnclosingBacktickName(`a+b.foo`) = (%q, %d, %d, true), want ok=false", name, openPos, closePos)
		}
		if name, openPos, closePos, ok := expandEnclosingBacktickName("`a`+foo`", 4, 7); ok {
			t.Fatalf("expandEnclosingBacktickName(`a`+foo`) = (%q, %d, %d, true), want ok=false", name, openPos, closePos)
		}
	})
}

func TestParseAlterTableOnlyCatalogThreePart(t *testing.T) {
	t.Parallel()

	input := "ALTER TABLE only.sch.tbl ADD COLUMN x INT;"
	if got := blankAlterTableCatalogPrefix(input); got != "ALTER TABLE      sch.tbl ADD COLUMN x INT;" {
		t.Fatalf("blankAlterTableCatalogPrefix(%q) = %q, want catalog prefix blanked", input, got)
	}
	if got := blankAlterTableCatalogPrefix("ALTER TABLE ONLY db.sch.tbl ADD COLUMN x INT;"); got != "ALTER TABLE ONLY    sch.tbl ADD COLUMN x INT;" {
		t.Fatalf("blankAlterTableCatalogPrefix(ONLY db.sch.tbl) = %q, want catalog prefix after ONLY blanked", got)
	}

	path := writeSQLTestFile(t, "alter_only_catalog.sql",
		"ALTER TABLE only.sch.tbl ADD COLUMN x INT;\n"+
			"ALTER TABLE only.sch.tbl ADD COLUMN IF NOT EXISTS y TEXT;\n",
	)
	got := parseSQLTestFile(t, path)

	assertSQLBucketContainsName(t, got, "sql_columns", "only.sch.tbl.x")
	assertSQLBucketContainsName(t, got, "sql_columns", "only.sch.tbl.y")
	assertSQLBucketMissingName(t, got, "sql_columns", "only.sch.tbl.tbl")
	assertSQLRelationshipExists(t, got, "HAS_COLUMN", "only.sch.tbl", "only.sch.tbl.x")
	assertSQLRelationshipExists(t, got, "HAS_COLUMN", "only.sch.tbl", "only.sch.tbl.y")
}

func TestParseQualifiedFieldParentGuardMatchesGrammar(t *testing.T) {
	t.Parallel()

	parser := newSQLTestParser(t)
	src := []byte("SELECT t.col FROM db.sch.t;")
	tree := parser.Parse(src, nil)
	defer tree.Close()

	var fieldRef *tree_sitter.Node
	var relationRef *tree_sitter.Node
	var walk func(n *tree_sitter.Node)
	walk = func(n *tree_sitter.Node) {
		if n.GrammarName() == "object_reference" {
			if p := n.Parent(); p != nil {
				switch p.GrammarName() {
				case "_qualified_field":
					fieldRef = n
				case "relation":
					relationRef = n
				}
			}
		}
		for _, c := range namedChildren(n) {
			walk(c)
		}
	}
	walk(tree.RootNode())

	if fieldRef == nil {
		t.Fatalf("expected object_reference under _qualified_field in %s", tree.RootNode().ToSexp())
	}
	if got := objectReferenceName(fieldRef, src); got != "t" {
		t.Fatalf("objectReferenceName(t.col) = %q, want %q (must not expand column qualifier)", got, "t")
	}
	if relationRef == nil {
		t.Fatalf("expected object_reference under relation in %s", tree.RootNode().ToSexp())
	}
	if got := objectReferenceName(relationRef, src); got != "db.sch.t" {
		t.Fatalf("objectReferenceName(db.sch.t) = %q, want %q", got, "db.sch.t")
	}
}
