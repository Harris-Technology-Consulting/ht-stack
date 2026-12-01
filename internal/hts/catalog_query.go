package hts

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

func runCatalogQuery(root string, cfg DataConfig, sql string) ([]map[string]string, error) {
	switch cfg.Engine {
	case "duckdb":
		return duckdbQuery(root, cfg, sql)
	case "postgres":
		return psqlQuery(root, cfg, sql)
	default:
		return nil, htsErr("no scanner for engine "+cfg.Engine, "use engine: duckdb for a local scan, or postgres with DATABASE_URL", 1)
	}
}

func catalogChildEnv() []string {
	var out []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if k == "CURSOR_AGENT" || k == "DUCKDB_AGENT_MODE" {
			continue
		}
		out = append(out, e)
	}
	out = append(out, "DUCKDB_AGENT_MODE=0")
	return out
}

func parseJSONRows(raw []byte) ([]map[string]string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("[]")) {
		return nil, nil
	}
	var anyRows []map[string]any
	if err := json.Unmarshal(raw, &anyRows); err != nil {
		return nil, htsErr("could not parse catalog JSON", strings.TrimSpace(string(raw)), 1)
	}
	var rows []map[string]string
	for _, src := range anyRows {
		row := map[string]string{}
		for k, v := range src {
			if v == nil {
				row[k] = ""
				continue
			}
			row[k] = strings.TrimSpace(strings.Trim(jsonString(v), `"`))
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func jsonString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		b, _ := json.Marshal(t)
		return strings.Trim(string(b), `"`)
	}
}

func duckdbQuery(root string, cfg DataConfig, sql string) ([]map[string]string, error) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		return nil, htsErr("duckdb CLI not on PATH", "brew install duckdb", 1)
	}
	db := duckdbFilePath(root, cfg)
	cmd := exec.Command("duckdb", "-no-agent", "-json", db, "-c", sql)
	cmd.Dir = root
	cmd.Env = catalogChildEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, htsErr("duckdb query failed", strings.TrimSpace(string(out)), 1)
	}
	return parseJSONRows(out)
}

func duckdbExecFile(root, db, seed string) error {
	if _, err := exec.LookPath("duckdb"); err != nil {
		return htsErr("duckdb CLI not on PATH", "brew install duckdb", 1)
	}
	cmd := exec.Command("duckdb", "-no-agent", db, "-f", seed)
	cmd.Dir = root
	cmd.Env = catalogChildEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return htsErr("duckdb seed failed", strings.TrimSpace(string(out)), 1)
	}
	return nil
}

func secretOrEnv(root, key string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	raw := readTextIfExists(secretsPath(root))
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func psqlQuery(root string, cfg DataConfig, sql string) ([]map[string]string, error) {
	if _, err := exec.LookPath("psql"); err != nil {
		return nil, htsErr("psql not on PATH", "install the Postgres client, or use engine: duckdb", 1)
	}
	url := secretOrEnv(root, "DATABASE_URL")
	if url == "" {
		url = secretOrEnv(root, "POSTGRES_URL")
	}
	if url == "" && cfg.Host != "" {
		return nil, htsErr("postgres scan needs DATABASE_URL", "set DATABASE_URL in .hts/secrets.env", 1)
	}
	if url == "" {
		return nil, htsErr("postgres scan needs DATABASE_URL", "set DATABASE_URL in .hts/secrets.env", 1)
	}
	cmd := exec.Command("psql", url, "--csv", "-c", sql)
	cmd.Dir = root
	cmd.Env = catalogChildEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, htsErr("psql query failed", strings.TrimSpace(string(out)), 1)
	}
	return parseCSVRows(out)
}

func parseCSVRows(raw []byte) ([]map[string]string, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimSpace(raw)))
	records, err := r.ReadAll()
	if err != nil {
		return nil, htsErr("could not parse catalog CSV", strings.TrimSpace(string(raw)), 1)
	}
	if len(records) < 2 {
		return nil, nil
	}
	head := records[0]
	var rows []map[string]string
	for _, rec := range records[1:] {
		row := map[string]string{}
		for i, h := range head {
			if i < len(rec) {
				row[h] = rec[i]
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func duckdbOnPath() bool {
	_, err := exec.LookPath("duckdb")
	return err == nil
}
