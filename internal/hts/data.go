package hts

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type DataConfig struct {
	Version      int    `json:"version"`
	Engine       string `json:"engine"`
	Account      string `json:"account"`
	Host         string `json:"host"`
	Database     string `json:"database"`
	SchemaSource string `json:"schema_source"`
	SchemaEnrich string `json:"schema_enrich"`
	Warehouse    string `json:"warehouse"`
	Role         string `json:"role"`
	Notes        string `json:"notes"`
}

func defaultDataConfig() DataConfig {
	return DataConfig{
		Version: 1, Engine: "snowflake", SchemaEnrich: "HT_ENRICHED",
		Notes: "You own this warehouse. HT Stack adds enrich-in-place layers and apps.",
	}
}

func dataConfigPath(root string) string { return filepath.Join(root, ".hts", "data.yaml") }

func serializeDataConfig(c DataConfig) string {
	q := strconv.Quote
	return strings.Join([]string{
		"# Pointers to your warehouse (no secrets here)",
		"# hts discover scans INFORMATION_SCHEMA into knowledge/warehouse.md (schema only).",
		"version: " + strconv.Itoa(c.Version),
		"engine: " + c.Engine + "  # snowflake | postgres | bigquery | duckdb | other",
		"account: " + q(c.Account),
		"host: " + q(c.Host),
		"database: " + q(c.Database),
		"schema_source: " + q(c.SchemaSource),
		"schema_enrich: " + q(c.SchemaEnrich),
		"warehouse: " + q(c.Warehouse),
		"role: " + q(c.Role),
		"notes: " + q(c.Notes),
		"",
	}, "\n")
}

func parseDataConfig(raw string) DataConfig {
	base := defaultDataConfig()
	if m := regexp.MustCompile(`(?:^|\n)engine:\s*([a-z]+)`).FindStringSubmatch(raw); m != nil && inList(dataEngines, m[1]) {
		base.Engine = m[1]
	}
	for _, key := range []string{"account", "host", "database", "schema_source", "schema_enrich", "warehouse", "role", "notes"} {
		m := regexp.MustCompile(`(?:^|\n)` + key + `:\s*"([^"]*)"`).FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		switch key {
		case "account":
			base.Account = m[1]
		case "host":
			base.Host = m[1]
		case "database":
			base.Database = m[1]
		case "schema_source":
			base.SchemaSource = m[1]
		case "schema_enrich":
			base.SchemaEnrich = m[1]
		case "warehouse":
			base.Warehouse = m[1]
		case "role":
			base.Role = m[1]
		case "notes":
			base.Notes = m[1]
		}
	}
	return base
}

func loadDataConfig(root string) *DataConfig {
	p := dataConfigPath(root)
	if !pathExists(p) {
		return nil
	}
	c := parseDataConfig(readTextIfExists(p))
	return &c
}

func ensureDataScaffold(root string) (created []string, config DataConfig) {
	ensureDir(filepath.Join(root, ".hts"))
	existing := loadDataConfig(root)
	p := dataConfigPath(root)
	if existing == nil {
		tpl := readFactory("templates/hts/data.yaml")
		if tpl != "" {
			writeText(p, tpl)
		} else {
			writeText(p, serializeDataConfig(defaultDataConfig()))
		}
		created = append(created, p)
	}
	enrichDoc := filepath.Join(root, "docs", "data-enrichment.md")
	if writeFileIfAbsent(enrichDoc, dataEnrichmentBody()) == "created" {
		created = append(created, enrichDoc)
	}
	if c := loadDataConfig(root); c != nil {
		config = *c
	} else {
		config = defaultDataConfig()
	}
	return created, config
}

func dataSecretEnvKeys(engine string) []string {
	switch engine {
	case "snowflake":
		return []string{"SNOWFLAKE_ACCOUNT", "SNOWFLAKE_USER", "SNOWFLAKE_PASSWORD", "SNOWFLAKE_PRIVATE_KEY"}
	case "postgres":
		return []string{"DATABASE_URL", "POSTGRES_URL", "PGPASSWORD"}
	case "bigquery":
		return []string{"GOOGLE_APPLICATION_CREDENTIALS", "BIGQUERY_PROJECT"}
	case "duckdb":
		return nil
	default:
		return []string{"DATA_API_URL", "DATA_API_TOKEN"}
	}
}

// dataEnrichmentBody is the docs/data-enrichment.md that `hts enable data` writes. Uninstall compares
// against it to tell an unchanged copy from one the user edited.
func dataEnrichmentBody() string {
	return strings.Join([]string{
		"# Data enrichment",
		"",
		"Raw data stays in your warehouse.",
		"HT Stack adds enrichment in a dedicated schema (see `.hts/data.yaml` → `schema_enrich`, default `HT_ENRICHED`).",
		"",
		"Do not copy this data into an HT Stack-owned warehouse.",
		"",
		"## Next",
		"",
		"1. Fill `.hts/data.yaml` pointers (account/host/database/schemas).",
		"2. Put credentials in `.hts/secrets.env` (see secrets.env.example).",
		"3. Run `hts discover` to scan INFORMATION_SCHEMA into knowledge/warehouse.md.",
		"4. SQL that writes new tables should land in `schema_enrich` only.",
		"",
	}, "\n")
}
