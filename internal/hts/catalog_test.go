package hts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogSQLRejectsBadSchema(t *testing.T) {
	if _, err := catalogTablesSQL("duckdb", []string{"RAW;DROP"}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := catalogColumnsSQL("postgres", []string{"ht-enriched"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestCatalogSQLUsesInformationSchema(t *testing.T) {
	sql, err := catalogTablesSQL("duckdb", []string{"RAW", "HT_ENRICHED"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "information_schema.tables") || !strings.Contains(sql, "'raw'") {
		t.Fatal(sql)
	}
	bq, err := catalogColumnsSQL("bigquery", []string{"RAW"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bq, "INFORMATION_SCHEMA.COLUMNS") {
		t.Fatal(bq)
	}
}

func TestRenderWarehouseMarkdown(t *testing.T) {
	md := renderWarehouseMarkdown(warehouseCatalog{
		Engine: "duckdb", Database: "warehouse/local.duckdb",
		Source: "RAW", Enrich: "HT_ENRICHED",
		Tables: []catalogTable{
			{Schema: "RAW", Name: "draws", Type: "BASE TABLE", Columns: []catalogColumn{
				{Name: "id", Type: "INTEGER", Nullable: "NO"},
				{Name: "status", Type: "VARCHAR", Nullable: "YES"},
			}},
		},
	})
	for _, want := range []string{warehouseBegin, warehouseEnd, "| id | INTEGER | NO |", "`duckdb`", "HT_ENRICHED", "_No tables._"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in\n%s", want, md)
		}
	}
}

func TestDiscoverDuckDBCatalog(t *testing.T) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("duckdb CLI not installed")
	}
	dir := tmpDir(t)
	htsRun(t, dir, []string{"init", "--json"}, nil)
	stdout, stderr, code := htsRun(t, dir, []string{"enable", "knowledge", "data", "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout, stderr)
	}
	writeText(filepath.Join(dir, ".hts", "data.yaml"), strings.Join([]string{
		"engine: duckdb",
		`database: "warehouse/local.duckdb"`,
		`schema_source: "RAW"`,
		`schema_enrich: "HT_ENRICHED"`,
		"",
	}, "\n"))
	ensureDir(filepath.Join(dir, "warehouse"))
	writeText(filepath.Join(dir, "warehouse", "seed.sql"), strings.Join([]string{
		`CREATE SCHEMA IF NOT EXISTS "RAW";`,
		`CREATE SCHEMA IF NOT EXISTS "HT_ENRICHED";`,
		`CREATE TABLE "RAW"."draws" (id INTEGER, status VARCHAR);`,
		"",
	}, "\n"))
	stdout, stderr, code = htsRun(t, dir, []string{"discover", "--json"}, nil)
	if code != 0 {
		t.Fatal(stdout, stderr)
	}
	body, err := os.ReadFile(filepath.Join(dir, "knowledge", "warehouse.md"))
	if err != nil {
		t.Fatal(err, stdout)
	}
	md := string(body)
	if !strings.Contains(md, "draws") || !strings.Contains(md, warehouseBegin) {
		t.Fatal(md, stdout)
	}
	idx := readText(filepath.Join(dir, "knowledge", "index.md"))
	if !strings.Contains(idx, "warehouse.md") {
		t.Fatal(idx)
	}
}
