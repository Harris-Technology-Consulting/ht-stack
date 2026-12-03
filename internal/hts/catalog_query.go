package hts

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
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
	out, _, err := runCatalogCmd(root, catalogChildEnv(), "duckdb query", "duckdb", "-no-agent", "-json", db, "-c", sql)
	if err != nil {
		return nil, err
	}
	return parseJSONRows(out)
}

func duckdbExecFile(root, db, seed string) error {
	if _, err := exec.LookPath("duckdb"); err != nil {
		return htsErr("duckdb CLI not on PATH", "brew install duckdb", 1)
	}
	_, _, err := runCatalogCmd(root, catalogChildEnv(), "duckdb seed", "duckdb", "-no-agent", db, "-f", seed)
	return err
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
	// The connection string holds the password. Hand it to psql through its environment, not argv:
	// command-line arguments are visible to every user on the machine (`ps`).
	pgEnv, err := pgEnvFromURL(url)
	if err != nil {
		return nil, err
	}
	out, _, err := runCatalogCmd(root, append(catalogChildEnv(), pgEnv...), "psql query", "psql", "--no-psqlrc", "--csv", "-c", sql)
	if err != nil {
		return nil, err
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

// runCatalogCmd runs a database CLI with a deadline (HTS_TIMEOUT, default 60s). It returns stdout and
// stderr separately so warnings on stderr cannot corrupt parsed output.
func runCatalogCmd(root string, env []string, what, name string, args ...string) ([]byte, []byte, error) {
	d := networkTimeout(60 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = root
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, nil, htsErr(what+" timed out after "+d.String(), timeoutHint, 1)
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		return nil, nil, htsErr(what+" failed", detail, 1)
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}

// pgEnvFromURL turns a postgres:// URL into libpq environment variables, so the password never
// appears on a command line.
func pgEnvFromURL(raw string) ([]string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		// Do not echo the value: it may contain a password.
		return nil, htsErr("DATABASE_URL is not a valid postgres:// URL", "expected postgres://user:password@host:5432/dbname", 1)
	}
	var env []string
	if h := u.Hostname(); h != "" {
		env = append(env, "PGHOST="+h)
	}
	if p := u.Port(); p != "" {
		env = append(env, "PGPORT="+p)
	}
	if u.User != nil {
		if name := u.User.Username(); name != "" {
			env = append(env, "PGUSER="+name)
		}
		if pw, ok := u.User.Password(); ok {
			env = append(env, "PGPASSWORD="+pw)
		}
	}
	if db := strings.TrimPrefix(u.Path, "/"); db != "" {
		env = append(env, "PGDATABASE="+db)
	}
	for key, values := range u.Query() {
		if len(values) == 0 {
			continue
		}
		switch key {
		case "host": // unix-socket URLs: postgres:///db?host=/var/run/postgresql
			env = append(env, "PGHOST="+values[0])
		case "sslmode":
			env = append(env, "PGSSLMODE="+values[0])
		case "sslrootcert":
			env = append(env, "PGSSLROOTCERT="+values[0])
		case "application_name":
			env = append(env, "PGAPPNAME="+values[0])
		case "connect_timeout":
			env = append(env, "PGCONNECT_TIMEOUT="+values[0])
		}
	}
	return env, nil
}

func duckdbOnPath() bool {
	_, err := exec.LookPath("duckdb")
	return err == nil
}
