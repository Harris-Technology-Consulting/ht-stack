package hts

import (
	"path/filepath"
	"regexp"
	"strings"
)

const (
	warehouseSliver = "warehouse.md"
	warehouseBegin  = "<!-- ht-stack:warehouse -->"
	warehouseEnd    = "<!-- /ht-stack:warehouse -->"
)

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type catalogColumn struct {
	Name     string
	Type     string
	Nullable string
}

type catalogTable struct {
	Schema  string
	Name    string
	Type    string
	Columns []catalogColumn
}

type warehouseCatalog struct {
	Engine   string
	Database string
	Source   string
	Enrich   string
	Tables   []catalogTable
}

func catalogSchemas(cfg DataConfig) []string {
	src := cfg.SchemaSource
	if src == "" {
		src = "RAW"
	}
	enrich := cfg.SchemaEnrich
	if enrich == "" {
		enrich = "HT_ENRICHED"
	}
	return []string{src, enrich}
}

func sqlInList(schemas []string) (string, error) {
	var parts []string
	seen := map[string]bool{}
	for _, s := range schemas {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !identRe.MatchString(s) {
			return "", htsErr("invalid schema name "+s, "schema names in .hts/data.yaml must be letters, digits, and underscore", 1)
		}
		key := strings.ToLower(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		parts = append(parts, "'"+key+"'")
	}
	if len(parts) == 0 {
		return "", htsErr("no schemas to scan", "set schema_source in .hts/data.yaml", 1)
	}
	return strings.Join(parts, ", "), nil
}

func catalogTablesSQL(engine string, schemas []string) (string, error) {
	in, err := sqlInList(schemas)
	if err != nil {
		return "", err
	}
	where := "LOWER(table_schema) IN (" + in + ")"
	from := "information_schema.tables"
	if engine == "bigquery" {
		from = "INFORMATION_SCHEMA.TABLES"
	}
	return "SELECT table_schema, table_name, table_type FROM " + from + " WHERE " + where + " AND table_type IN ('BASE TABLE', 'VIEW') ORDER BY table_schema, table_name", nil
}

func catalogColumnsSQL(engine string, schemas []string) (string, error) {
	in, err := sqlInList(schemas)
	if err != nil {
		return "", err
	}
	where := "LOWER(table_schema) IN (" + in + ")"
	from := "information_schema.columns"
	if engine == "bigquery" {
		from = "INFORMATION_SCHEMA.COLUMNS"
	}
	return "SELECT table_schema, table_name, column_name, data_type, is_nullable FROM " + from + " WHERE " + where + " ORDER BY table_schema, table_name, ordinal_position", nil
}

func rowGet(row map[string]string, keys ...string) string {
	for _, k := range keys {
		if v, ok := row[k]; ok && v != "" {
			return v
		}
		if v, ok := row[strings.ToLower(k)]; ok && v != "" {
			return v
		}
		if v, ok := row[strings.ToUpper(k)]; ok && v != "" {
			return v
		}
	}
	return ""
}

func buildCatalog(cfg DataConfig, tableRows, colRows []map[string]string) warehouseCatalog {
	src, enrich := catalogSchemas(cfg)[0], catalogSchemas(cfg)[1]
	cat := warehouseCatalog{
		Engine:   cfg.Engine,
		Database: cfg.Database,
		Source:   src,
		Enrich:   enrich,
	}
	index := map[string]int{}
	for _, row := range tableRows {
		sch := rowGet(row, "table_schema")
		name := rowGet(row, "table_name")
		if sch == "" || name == "" {
			continue
		}
		key := strings.ToLower(sch) + "." + strings.ToLower(name)
		index[key] = len(cat.Tables)
		cat.Tables = append(cat.Tables, catalogTable{
			Schema: sch,
			Name:   name,
			Type:   rowGet(row, "table_type"),
		})
	}
	for _, row := range colRows {
		sch := rowGet(row, "table_schema")
		name := rowGet(row, "table_name")
		col := rowGet(row, "column_name")
		if sch == "" || name == "" || col == "" {
			continue
		}
		key := strings.ToLower(sch) + "." + strings.ToLower(name)
		i, ok := index[key]
		if !ok {
			i = len(cat.Tables)
			index[key] = i
			cat.Tables = append(cat.Tables, catalogTable{Schema: sch, Name: name, Type: "BASE TABLE"})
		}
		cat.Tables[i].Columns = append(cat.Tables[i].Columns, catalogColumn{
			Name:     col,
			Type:     rowGet(row, "data_type"),
			Nullable: rowGet(row, "is_nullable"),
		})
	}
	return cat
}

func tablesInSchema(cat warehouseCatalog, schema string) []catalogTable {
	want := strings.ToLower(schema)
	var out []catalogTable
	for _, t := range cat.Tables {
		if strings.ToLower(t.Schema) == want {
			out = append(out, t)
		}
	}
	return out
}

func renderTable(t catalogTable) []string {
	lines := []string{"### " + t.Name}
	if t.Type != "" && !strings.EqualFold(t.Type, "BASE TABLE") {
		lines = append(lines, "", "_"+t.Type+"_")
	}
	lines = append(lines, "", "| Column | Type | Null |", "| --- | --- | --- |")
	if len(t.Columns) == 0 {
		lines = append(lines, "| _none_ |  |  |")
		return lines
	}
	for _, c := range t.Columns {
		lines = append(lines, "| "+c.Name+" | "+c.Type+" | "+c.Nullable+" |")
	}
	return lines
}

func renderSchema(title, schema string, cat warehouseCatalog) []string {
	lines := []string{"## " + title, ""}
	tables := tablesInSchema(cat, schema)
	if len(tables) == 0 {
		return append(lines, "_No tables._", "")
	}
	for i, t := range tables {
		lines = append(lines, renderTable(t)...)
		lines = append(lines, "")
		if i < len(tables)-1 {
			_ = i
		}
	}
	return lines
}

func renderWarehouseMarkdown(cat warehouseCatalog) string {
	db := cat.Database
	if db == "" {
		db = "(unset)"
	}
	lines := []string{
		warehouseBegin,
		"# Warehouse",
		"",
		"Generated by `hts discover` from INFORMATION_SCHEMA. Schema only — no row data. Re-run to refresh.",
		"",
		"- Engine: `" + cat.Engine + "`",
		"- Database: `" + db + "`",
		"- Source: `" + cat.Source + "`",
		"- Enrich: `" + cat.Enrich + "`",
		"",
	}
	lines = append(lines, renderSchema("Source (`"+cat.Source+"`)", cat.Source, cat)...)
	lines = append(lines, renderSchema("Enrich (`"+cat.Enrich+"`)", cat.Enrich, cat)...)
	lines = append(lines, warehouseEnd, "")
	return strings.Join(lines, "\n")
}

func warehouseSliverPath(root string) string {
	tree := knowledgeTree
	if kb := loadKb(root); kb != nil && kb.Tree != "" {
		tree = kb.Tree
	}
	return filepath.Join(root, tree, warehouseSliver)
}

func ensureWarehouseIndexLink(indexPath string) {
	raw := readTextIfExists(indexPath)
	if raw == "" || strings.Contains(raw, warehouseSliver) {
		return
	}
	block := warehouseIndexBlock()
	if !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	writeText(indexPath, raw+block)
}

func writeWarehouseSliver(root string, cat warehouseCatalog) string {
	p := warehouseSliverPath(root)
	writeText(p, renderWarehouseMarkdown(cat))
	return p
}

func scanWarehouse(root string, cfg DataConfig) (warehouseCatalog, error) {
	schemas := catalogSchemas(cfg)
	tSQL, err := catalogTablesSQL(cfg.Engine, schemas)
	if err != nil {
		return warehouseCatalog{}, err
	}
	cSQL, err := catalogColumnsSQL(cfg.Engine, schemas)
	if err != nil {
		return warehouseCatalog{}, err
	}
	tableRows, err := runCatalogQuery(root, cfg, tSQL)
	if err != nil {
		return warehouseCatalog{}, err
	}
	colRows, err := runCatalogQuery(root, cfg, cSQL)
	if err != nil {
		return warehouseCatalog{}, err
	}
	return buildCatalog(cfg, tableRows, colRows), nil
}

func duckdbFilePath(root string, cfg DataConfig) string {
	p := cfg.Database
	if p == "" {
		p = filepath.Join("warehouse", "local.duckdb")
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

func seedSQLPath(root string) string {
	for _, rel := range []string{"warehouse/seed.sql", ".hts/seed.sql"} {
		p := filepath.Join(root, rel)
		if pathExists(p) {
			return p
		}
	}
	return ""
}

func discoverWarehouse(root string) (sliver string, tables int, err error) {
	cfg := loadDataConfig(root)
	if cfg == nil {
		return "", 0, nil
	}
	stop := spin("Scanning warehouse catalog (" + cfg.Engine + ")…")
	defer stop()
	if err := prepareCatalog(root, *cfg); err != nil {
		return "", 0, err
	}
	cat, err := scanWarehouse(root, *cfg)
	if err != nil {
		return "", 0, err
	}
	p := writeWarehouseSliver(root, cat)
	idx := knowledgeIndexPath(root, "")
	if kb := loadKb(root); kb != nil {
		idx = knowledgeIndexPath(root, kb.Tree)
	}
	ensureWarehouseIndexLink(idx)
	return p, len(cat.Tables), nil
}

func prepareCatalog(root string, cfg DataConfig) error {
	if cfg.Engine != "duckdb" {
		return nil
	}
	db := duckdbFilePath(root, cfg)
	if pathExists(db) {
		return nil
	}
	seed := seedSQLPath(root)
	if seed == "" {
		return htsErr("duckdb file missing: "+db, "add warehouse/seed.sql (or .hts/seed.sql) and re-run `hts discover`", 1)
	}
	ensureDir(filepath.Dir(db))
	return duckdbExecFile(root, db, seed)
}

// warehouseIndexBlock is the link that discover appends to knowledge/index.md.
func warehouseIndexBlock() string {
	return "\n## Warehouse\n\n- [Catalog](" + warehouseSliver + ") — generated from INFORMATION_SCHEMA. Re-run `hts discover` to refresh.\n"
}
