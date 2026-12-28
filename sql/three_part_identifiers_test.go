// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package sql

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSnowflakeCreateOrReplaceMaterializedViewThreePart(t *testing.T) {
	t.Parallel()

	path := writeSQLTestFile(t, "snowflake_mv.sql", `CREATE OR REPLACE MATERIALIZED VIEW ANALYTICS_DB.REPORTING.MV_DAILY_METRICS AS
SELECT e.event_day, count(*) AS total
FROM ANALYTICS_DB.RAW.DAILY_EVENTS e
JOIN ANALYTICS_DB.RAW.USERS AS u ON u.id = e.user_id;
`)

	got := parseSQLTestFile(t, path)

	assertSQLBucketContainsName(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS")
	assertSQLBucketMissingName(t, got, "sql_views", "ANALYTICS_DB.REPORTING")
	assertSQLBucketStringField(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "qualified_name", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS")
	assertSQLBucketStringField(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "schema", "ANALYTICS_DB.REPORTING")
	assertSQLBucketStringField(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "view_kind", "materialized")
	assertSQLBucketStringSlice(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "source_tables",
		[]string{"ANALYTICS_DB.RAW.DAILY_EVENTS", "ANALYTICS_DB.RAW.USERS"})
	assertSQLRelationshipExists(t, got, "READS_FROM", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "ANALYTICS_DB.RAW.DAILY_EVENTS")
	assertSQLRelationshipExists(t, got, "READS_FROM", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "ANALYTICS_DB.RAW.USERS")
	assertSQLRelationshipMissing(t, got, "READS_FROM", "ANALYTICS_DB.REPORTING.MV_DAILY_METRICS", "ANALYTICS_DB.RAW")
}

func TestParseOneTwoAndThreePartIdentifiersAcrossStatements(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		tableName string
		refTable  string
		viewName  string
		mvName    string
		orView    string
		orMV      string
		orTable   string
		indexName string
		trgName   string
		fnName    string
		wantSch   string
	}{
		{
			name:      "1-part",
			tableName: "DAILY_EVENTS",
			refTable:  "ORGS",
			viewName:  "V_DAILY",
			mvName:    "MV_DAILY",
			orView:    "V_DAILY_REPLACED",
			orMV:      "MV_DAILY_REPLACED",
			orTable:   "DAILY_STAGE",
			indexName: "idx_daily",
			trgName:   "trg_daily",
			fnName:    "touch_daily",
			wantSch:   "",
		},
		{
			name:      "2-part",
			tableName: "RAW.DAILY_EVENTS",
			refTable:  "CORE.ORGS",
			viewName:  "REPORTING.V_DAILY",
			mvName:    "REPORTING.MV_DAILY",
			orView:    "REPORTING.V_DAILY_REPLACED",
			orMV:      "REPORTING.MV_DAILY_REPLACED",
			orTable:   "RAW.DAILY_STAGE",
			indexName: "idx_daily",
			trgName:   "RAW.trg_daily",
			fnName:    "RAW.touch_daily",
			wantSch:   "RAW",
		},
		{
			name:      "3-part",
			tableName: "ANALYTICS_DB.RAW.DAILY_EVENTS",
			refTable:  "ANALYTICS_DB.CORE.ORGS",
			viewName:  "ANALYTICS_DB.REPORTING.V_DAILY",
			mvName:    "ANALYTICS_DB.REPORTING.MV_DAILY",
			orView:    "ANALYTICS_DB.REPORTING.V_DAILY_REPLACED",
			orMV:      "ANALYTICS_DB.REPORTING.MV_DAILY_REPLACED",
			orTable:   "ANALYTICS_DB.RAW.DAILY_STAGE",
			indexName: "ANALYTICS_DB.RAW.idx_daily",
			trgName:   "ANALYTICS_DB.RAW.trg_daily",
			fnName:    "ANALYTICS_DB.RAW.touch_daily",
			wantSch:   "ANALYTICS_DB.RAW",
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sqlText := strings.Join([]string{
				"CREATE TABLE " + tc.refTable + " (id INT PRIMARY KEY);",
				"CREATE TABLE " + tc.tableName + " (id INT PRIMARY KEY, org_id INT REFERENCES " + tc.refTable + "(id));",
				"CREATE OR REPLACE TABLE " + tc.orTable + " (id INT PRIMARY KEY, label TEXT);",
				"ALTER TABLE " + tc.tableName + " ADD COLUMN region TEXT;",
				"CREATE VIEW " + tc.viewName + " (id) AS SELECT e.id FROM " + tc.tableName + " e JOIN " + tc.refTable + " o ON o.id = e.org_id;",
				"CREATE OR REPLACE VIEW " + tc.orView + " AS SELECT id FROM " + tc.tableName + ";",
				"CREATE MATERIALIZED VIEW " + tc.mvName + " (id) AS SELECT id FROM " + tc.tableName + ";",
				"CREATE OR REPLACE MATERIALIZED VIEW " + tc.orMV + " AS SELECT id FROM " + tc.tableName + ";",
				"CREATE INDEX " + tc.indexName + " ON " + tc.tableName + " (id);",
				"CREATE OR REPLACE FUNCTION " + tc.fnName + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE " + tc.orTable + " SET label = 'ok'; RETURN NEW; END; $$;",
				"CREATE TRIGGER " + tc.trgName + " BEFORE UPDATE ON " + tc.tableName + " FOR EACH ROW EXECUTE FUNCTION " + tc.fnName + "();",
			}, "\n\n") + "\n"

			path := writeSQLTestFile(t, "schema.sql", sqlText)
			got := parseSQLTestFile(t, path)

			// CREATE TABLE + columns + inline REFERENCES
			assertSQLBucketContainsName(t, got, "sql_tables", tc.tableName)
			assertSQLBucketStringField(t, got, "sql_tables", tc.tableName, "qualified_name", tc.tableName)
			assertSQLBucketStringField(t, got, "sql_tables", tc.tableName, "schema", tc.wantSch)
			assertSQLBucketStringSlice(t, got, "sql_tables", tc.tableName, "referenced_tables", []string{tc.refTable})
			assertSQLRelationshipExists(t, got, "REFERENCES_TABLE", tc.tableName, tc.refTable)
			assertSQLBucketContainsName(t, got, "sql_columns", tc.tableName+".id")
			assertSQLBucketContainsName(t, got, "sql_columns", tc.tableName+".org_id")

			// CREATE OR REPLACE TABLE + preserved original IndexSource
			assertSQLBucketContainsName(t, got, "sql_tables", tc.orTable)
			assertSQLBucketContainsName(t, got, "sql_columns", tc.orTable+".label")
			orTableSource := sqlBucketSource(got, "sql_tables", tc.orTable)
			if !strings.Contains(orTableSource, "CREATE OR REPLACE TABLE") {
				t.Fatalf("CREATE OR REPLACE TABLE indexed source = %q, want original header", orTableSource)
			}

			// ALTER TABLE ADD COLUMN
			assertSQLBucketContainsName(t, got, "sql_columns", tc.tableName+".region")
			assertSQLRelationshipExists(t, got, "HAS_COLUMN", tc.tableName, tc.tableName+".region")
			// Guard against tree-sitter shifting the 3rd table segment into add_column.
			assertSQLBucketMissingName(t, got, "sql_columns", tc.tableName+".DAILY_EVENTS")

			// Views & Materialized Views (with and without OR REPLACE, with column lists)
			for _, view := range []string{tc.viewName, tc.orView, tc.mvName, tc.orMV} {
				assertSQLBucketContainsName(t, got, "sql_views", view)
				assertSQLRelationshipExists(t, got, "READS_FROM", view, tc.tableName)
			}
			wantViewSources := []string{tc.refTable, tc.tableName}
			if tc.tableName < tc.refTable {
				wantViewSources = []string{tc.tableName, tc.refTable}
			}
			assertSQLBucketStringSlice(t, got, "sql_views", tc.viewName, "source_tables", wantViewSources)
			assertSQLBucketStringField(t, got, "sql_views", tc.mvName, "view_kind", "materialized")
			assertSQLBucketStringField(t, got, "sql_views", tc.orMV, "view_kind", "materialized")

			// CREATE INDEX
			assertSQLBucketContainsName(t, got, "sql_indexes", tc.indexName)
			assertSQLBucketStringField(t, got, "sql_indexes", tc.indexName, "table_name", tc.tableName)
			assertSQLRelationshipExists(t, got, "INDEXES", tc.indexName, tc.tableName)

			// CREATE FUNCTION + WRITES_TO
			assertSQLBucketContainsName(t, got, "sql_functions", tc.fnName)
			assertSQLBucketStringSlice(t, got, "sql_functions", tc.fnName, "write_tables", []string{tc.orTable})
			assertSQLRelationshipExists(t, got, "WRITES_TO", tc.fnName, tc.orTable)
			assertSQLRelationshipMissing(t, got, "READS_FROM", tc.fnName, tc.orTable)

			// CREATE TRIGGER
			assertSQLBucketContainsName(t, got, "sql_triggers", tc.trgName)
			assertSQLBucketStringField(t, got, "sql_triggers", tc.trgName, "table_name", tc.tableName)
			assertSQLBucketStringField(t, got, "sql_triggers", tc.trgName, "function_name", tc.fnName)
			assertSQLRelationshipExists(t, got, "TRIGGERS_ON", tc.trgName, tc.tableName)
			assertSQLRelationshipExists(t, got, "EXECUTES", tc.trgName, tc.fnName)
		})
	}
}

func TestParseQuotedThreePartIdentifiers(t *testing.T) {
	t.Parallel()

	t.Run("double-quoted", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "double_quoted.sql", `CREATE OR REPLACE MATERIALIZED VIEW "ANALYTICS_DB"."REPORTING"."MV_DAILY" AS
SELECT * FROM "ANALYTICS_DB"."RAW"."DAILY_EVENTS" e
JOIN "my-db"."my-schema"."my-users" u ON u.id = e.user_id;

CREATE TABLE "my-db"."my-schema"."my-events" (
  id INT PRIMARY KEY,
  FOREIGN KEY (id) REFERENCES "my-db"."my-schema"."my-users"(id)
);
`)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY")
		assertSQLBucketStringSlice(t, got, "sql_views", "ANALYTICS_DB.REPORTING.MV_DAILY", "source_tables",
			[]string{"ANALYTICS_DB.RAW.DAILY_EVENTS", "my-db.my-schema.my-users"})
		assertSQLBucketContainsName(t, got, "sql_tables", "my-db.my-schema.my-events")
		assertSQLBucketStringSlice(t, got, "sql_tables", "my-db.my-schema.my-events", "referenced_tables",
			[]string{"my-db.my-schema.my-users"})
	})

	t.Run("backtick-quoted per-segment and hyphenated", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "backtick.sql",
			"CREATE VIEW `my_proj`.`my_ds`.`my_view` AS SELECT * FROM `my_proj`.`my_ds`.`my_table`;\n\n"+
				"CREATE OR REPLACE VIEW `proj-1`.`dataset_1`.`daily_metrics` AS\n"+
				"SELECT * FROM `proj-1`.`dataset_1`.`raw_events` e\n"+
				"JOIN `proj-2`.`dataset_2`.`users` u ON u.id = e.uid;\n\n"+
				"ALTER TABLE `my_proj`.`my_ds`.`my_table` ADD COLUMN `region` TEXT;\n",
		)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_views", "my_proj.my_ds.my_view")
		assertSQLBucketStringSlice(t, got, "sql_views", "my_proj.my_ds.my_view", "source_tables",
			[]string{"my_proj.my_ds.my_table"})
		assertSQLBucketContainsName(t, got, "sql_views", "proj-1.dataset_1.daily_metrics")
		assertSQLBucketStringSlice(t, got, "sql_views", "proj-1.dataset_1.daily_metrics", "source_tables",
			[]string{"proj-1.dataset_1.raw_events", "proj-2.dataset_2.users"})
		assertSQLBucketContainsName(t, got, "sql_columns", "my_proj.my_ds.my_table.region")
	})

	t.Run("bigquery single-backtick 3-part", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "bigquery.sql",
			"CREATE OR REPLACE VIEW `proj-1.dataset_1.daily_metrics` AS\n"+
				"SELECT * FROM `proj-1.dataset_1.raw_events`;\n\n"+
				"CREATE MATERIALIZED VIEW `my_proj.my_ds.mv_totals` AS\n"+
				"SELECT * FROM `my_proj.my_ds.orders`;\n",
		)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_views", "proj-1.dataset_1.daily_metrics")
		assertSQLBucketStringSlice(t, got, "sql_views", "proj-1.dataset_1.daily_metrics", "source_tables",
			[]string{"proj-1.dataset_1.raw_events"})
		assertSQLBucketContainsName(t, got, "sql_views", "my_proj.my_ds.mv_totals")
		assertSQLBucketStringSlice(t, got, "sql_views", "my_proj.my_ds.mv_totals", "source_tables",
			[]string{"my_proj.my_ds.orders"})
	})

	t.Run("mssql bracket-quoted 3-part", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "mssql.sql", `CREATE TABLE [MyDB].[dbo].[Orders] (
  [OrderID] INT NOT NULL
);

ALTER TABLE [MyDB].[dbo].[Orders] ADD COLUMN [Total] INT;

CREATE VIEW [MyDB].[dbo].[OrderSummary] AS
SELECT o.OrderID
FROM [MyDB].[dbo].[Orders] o
JOIN [MyDB].[dbo].[Customers] c ON c.ID = o.CustomerID;

CREATE INDEX [idx_orders] ON [MyDB].[dbo].[Orders] ([OrderID]);

CREATE TRIGGER [trg_orders] BEFORE UPDATE ON [MyDB].[dbo].[Orders]
FOR EACH ROW EXECUTE FUNCTION [MyDB].[dbo].[fn_touch]();
`)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_tables", "MyDB.dbo.Orders")
		assertSQLBucketContainsName(t, got, "sql_columns", "MyDB.dbo.Orders.OrderID")
		assertSQLBucketContainsName(t, got, "sql_columns", "MyDB.dbo.Orders.Total")
		assertSQLBucketContainsName(t, got, "sql_views", "MyDB.dbo.OrderSummary")
		assertSQLBucketStringSlice(t, got, "sql_views", "MyDB.dbo.OrderSummary", "source_tables",
			[]string{"MyDB.dbo.Customers", "MyDB.dbo.Orders"})
		assertSQLBucketContainsName(t, got, "sql_indexes", "idx_orders")
		assertSQLBucketStringField(t, got, "sql_indexes", "idx_orders", "table_name", "MyDB.dbo.Orders")
		assertSQLBucketContainsName(t, got, "sql_triggers", "trg_orders")
		assertSQLBucketStringField(t, got, "sql_triggers", "trg_orders", "table_name", "MyDB.dbo.Orders")
		assertSQLBucketStringField(t, got, "sql_triggers", "trg_orders", "function_name", "MyDB.dbo.fn_touch")
	})

	t.Run("spaces around dots and no trailing token bleed", func(t *testing.T) {
		t.Parallel()

		path := writeSQLTestFile(t, "boundaries.sql", `CREATE VIEW db . sch . vw (a, b) AS
SELECT t1.*
FROM db . sch . tbl1 t1, db.sch.tbl2 AS t2;

CREATE OR REPLACE TRANSIENT TABLE ANALYTICS_DB.REPORTING.T_DAILY AS
SELECT * FROM ANALYTICS_DB.RAW.DAILY_EVENTS;
`)
		got := parseSQLTestFile(t, path)

		assertSQLBucketContainsName(t, got, "sql_views", "db.sch.vw")
		assertSQLBucketStringSlice(t, got, "sql_views", "db.sch.vw", "source_tables",
			[]string{"db.sch.tbl1", "db.sch.tbl2"})
		assertSQLBucketContainsName(t, got, "sql_tables", "ANALYTICS_DB.REPORTING.T_DAILY")
	})
}

func TestParseThreePartDMLAndMigrations(t *testing.T) {
	t.Parallel()

	path := writeSQLTestFile(
		t,
		filepath.Join("prisma", "migrations", "20261228_three_part", "migration.sql"),
		`CREATE OR REPLACE TABLE ANALYTICS_DB.RAW.DAILY_EVENTS (
  id BIGINT PRIMARY KEY
);

ALTER TABLE ANALYTICS_DB.RAW.DAILY_EVENTS
  ADD COLUMN IF NOT EXISTS region TEXT,
  ADD COLUMN country TEXT;

ALTER TABLE ANALYTICS_DB.RAW.LINE_ITEMS
  ADD CONSTRAINT fk_order FOREIGN KEY (order_id) REFERENCES ANALYTICS_DB.RAW.ORDERS (id);

CREATE OR REPLACE PROCEDURE ANALYTICS_DB.RAW.SYNC_DAILY()
LANGUAGE plpgsql
AS $$
BEGIN
  INSERT INTO ANALYTICS_DB.STAGE.EVENTS SELECT * FROM ANALYTICS_DB.RAW.DAILY_EVENTS;
  UPDATE ANALYTICS_DB.STAGE.SUMMARY SET total = 1;
  DELETE FROM ANALYTICS_DB.RAW.OLD_EVENTS WHERE id < 10;
END;
$$;

DROP TABLE IF EXISTS ANALYTICS_DB.RAW.LEGACY_EVENTS, ANALYTICS_DB.RAW.LEGACY_USERS CASCADE;
`,
	)

	got := parseSQLTestFile(t, path)

	assertSQLBucketContainsName(t, got, "sql_tables", "ANALYTICS_DB.RAW.DAILY_EVENTS")
	assertSQLBucketContainsName(t, got, "sql_columns", "ANALYTICS_DB.RAW.DAILY_EVENTS.region")
	assertSQLBucketContainsName(t, got, "sql_columns", "ANALYTICS_DB.RAW.DAILY_EVENTS.country")
	assertSQLBucketMissingName(t, got, "sql_columns", "ANALYTICS_DB.RAW.LINE_ITEMS.LINE_ITEMS")

	assertSQLBucketContainsName(t, got, "sql_functions", "ANALYTICS_DB.RAW.SYNC_DAILY")
	assertSQLBucketStringSlice(t, got, "sql_functions", "ANALYTICS_DB.RAW.SYNC_DAILY", "source_tables",
		[]string{"ANALYTICS_DB.RAW.DAILY_EVENTS"})
	assertSQLBucketStringSlice(t, got, "sql_functions", "ANALYTICS_DB.RAW.SYNC_DAILY", "write_tables",
		[]string{"ANALYTICS_DB.RAW.OLD_EVENTS", "ANALYTICS_DB.STAGE.EVENTS", "ANALYTICS_DB.STAGE.SUMMARY"})

	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.DAILY_EVENTS", "create", 1)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.DAILY_EVENTS", "alter", 5)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.LINE_ITEMS", "alter", 9)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.ORDERS", "references", 10)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.LEGACY_EVENTS", "drop", 22)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.LEGACY_USERS", "drop", 22)
}

func TestParseThreePartMultilineCommentsCTEAndQuotedDrop(t *testing.T) {
	t.Parallel()

	path := writeSQLTestFile(
		t,
		filepath.Join("prisma", "migrations", "20261228_multiline_three_part", "migration.sql"),
		"-- leading comment\n"+
			"CREATE /* inline */ OR\n"+
			"REPLACE\n"+
			"TABLE ANALYTICS_DB.RAW.MULTILINE_TBL (\n"+
			"  id INT PRIMARY KEY\n"+
			");\n\n"+
			"ALTER TABLE IF EXISTS ANALYTICS_DB -- catalog comment\n"+
			".RAW.MULTILINE_TBL\n"+
			"  ADD COLUMN status TEXT;\n\n"+
			"CREATE VIEW ANALYTICS_DB.REPORTING.V_CTE AS\n"+
			"WITH recent AS (\n"+
			"  SELECT id FROM ANALYTICS_DB.RAW.MULTILINE_TBL\n"+
			")\n"+
			"SELECT r.id FROM recent r JOIN ANALYTICS_DB.CORE.ORGS o ON o.id = r.id;\n\n"+
			"DROP TABLE IF EXISTS `proj-1`.`ds`.`old_t1`, `proj-1`.`ds`.`old_t2` CASCADE;\n",
	)

	got := parseSQLTestFile(t, path)

	assertSQLBucketContainsName(t, got, "sql_tables", "ANALYTICS_DB.RAW.MULTILINE_TBL")
	assertSQLBucketContainsName(t, got, "sql_columns", "ANALYTICS_DB.RAW.MULTILINE_TBL.id")
	assertSQLBucketContainsName(t, got, "sql_columns", "ANALYTICS_DB.RAW.MULTILINE_TBL.status")
	assertSQLBucketContainsName(t, got, "sql_views", "ANALYTICS_DB.REPORTING.V_CTE")
	assertSQLBucketStringSlice(t, got, "sql_views", "ANALYTICS_DB.REPORTING.V_CTE", "source_tables",
		[]string{"ANALYTICS_DB.CORE.ORGS", "ANALYTICS_DB.RAW.MULTILINE_TBL", "recent"})
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.MULTILINE_TBL", "create", 2)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "ANALYTICS_DB.RAW.MULTILINE_TBL", "alter", 8)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "proj-1.ds.old_t1", "drop", 18)
	assertSQLMigrationTarget(t, got, "prisma", "SqlTable", "proj-1.ds.old_t2", "drop", 18)
}

func TestScanSQLIdentifierBackwardHandlesQuotesAndRejectsNonIdentifiers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		src       string
		wantPart  string
		wantStart int
		wantOK    bool
	}{
		{name: "unquoted", src: "FROM analytics_db", wantPart: "analytics_db", wantStart: 5, wantOK: true},
		{name: "double-quoted escaped", src: `FROM "my""db"`, wantPart: `"my""db"`, wantStart: 5, wantOK: true},
		{name: "backtick-quoted hyphen", src: "FROM `proj-1`", wantPart: "`proj-1`", wantStart: 5, wantOK: true},
		{name: "bracket-quoted escaped", src: "FROM [my]]db]", wantPart: "[my]]db]", wantStart: 5, wantOK: true},
		{name: "reject unescaped closing bracket inside brackets", src: "SELECT [a] + foo]", wantOK: false},
		{name: "reject numeric literal", src: "SELECT 123", wantOK: false},
		{name: "reject punctuation", src: "SELECT *", wantOK: false},
		{name: "reject empty", src: "", wantOK: false},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			part, start, ok := scanSQLIdentifierBackward(tc.src, len(tc.src))
			if ok != tc.wantOK || part != tc.wantPart || start != tc.wantStart {
				t.Fatalf("scanSQLIdentifierBackward(%q) = (%q, %d, %v), want (%q, %d, %v)",
					tc.src, part, start, ok, tc.wantPart, tc.wantStart, tc.wantOK)
			}
		})
	}
}

func assertSQLBucketStringField(
	t *testing.T,
	payload map[string]any,
	bucket string,
	name string,
	key string,
	want string,
) {
	t.Helper()

	items, _ := payload[bucket].([]map[string]any)
	for _, item := range items {
		gotName, _ := item["name"].(string)
		if gotName != name {
			continue
		}
		got, _ := item[key].(string)
		if got != want {
			t.Fatalf("%s[%q][%q] = %q, want %q", bucket, name, key, got, want)
		}
		return
	}
	t.Fatalf("%s missing name %q in %#v", bucket, name, items)
}
