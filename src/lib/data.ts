import { join } from "node:path";
import {
  pathExists,
  readTextIfExists,
  writeFileIfAbsent,
  writeText,
  ensureDir,
  packageRoot,
  readText,
} from "./fs.ts";

export const DATA_ENGINES = ["snowflake", "postgres", "bigquery", "other"] as const;
export type DataEngine = (typeof DATA_ENGINES)[number];

export type DataConfig = {
  version: 1;
  engine: DataEngine;
  account: string;
  host: string;
  database: string;
  schema_source: string;
  schema_enrich: string;
  warehouse: string;
  role: string;
  notes: string;
};

export function defaultDataConfig(partial?: Partial<DataConfig>): DataConfig {
  return {
    version: 1,
    engine: "snowflake",
    account: "",
    host: "",
    database: "",
    schema_source: "",
    schema_enrich: "HT_ENRICHED",
    warehouse: "",
    role: "",
    notes: "Client owns data; HT Stack adds enrich-in-place layers and apps.",
    ...partial,
  };
}

export function dataConfigPath(root: string): string {
  return join(root, ".hts", "data.yaml");
}

export function serializeDataConfig(c: DataConfig): string {
  return [
    `# Client-owned data plane pointers (no secrets here)`,
    `# Enrichment runs IN their account — raw data stays theirs.`,
    `version: ${c.version}`,
    `engine: ${c.engine}  # snowflake | postgres | bigquery | other`,
    `account: ${JSON.stringify(c.account)}`,
    `host: ${JSON.stringify(c.host)}`,
    `database: ${JSON.stringify(c.database)}`,
    `schema_source: ${JSON.stringify(c.schema_source)}`,
    `schema_enrich: ${JSON.stringify(c.schema_enrich)}`,
    `warehouse: ${JSON.stringify(c.warehouse)}`,
    `role: ${JSON.stringify(c.role)}`,
    `notes: ${JSON.stringify(c.notes)}`,
    "",
  ].join("\n");
}

export function parseDataConfig(raw: string): DataConfig {
  const base = defaultDataConfig();
  const engine = /(?:^|\n)engine:\s*([a-z]+)/.exec(raw);
  if (engine && (DATA_ENGINES as readonly string[]).includes(engine[1])) {
    base.engine = engine[1] as DataEngine;
  }
  for (const key of [
    "account",
    "host",
    "database",
    "schema_source",
    "schema_enrich",
    "warehouse",
    "role",
    "notes",
  ] as const) {
    const m = new RegExp(`(?:^|\\n)${key}:\\s*"([^"]*)"`).exec(raw);
    if (m) base[key] = m[1];
  }
  return base;
}

export function loadDataConfig(root: string): DataConfig | null {
  const path = dataConfigPath(root);
  if (!pathExists(path)) return null;
  return parseDataConfig(readTextIfExists(path) || "");
}

export function ensureDataScaffold(
  root: string,
  partial?: Partial<DataConfig>,
): { created: string[]; config: DataConfig } {
  ensureDir(join(root, ".hts"));
  const created: string[] = [];
  const existing = loadDataConfig(root);
  const config = existing ?? defaultDataConfig(partial);
  const path = dataConfigPath(root);

  if (!existing) {
    const template = join(packageRoot(), "templates", "hts", "data.yaml");
    if (pathExists(template) && !partial) {
      writeText(path, readText(template));
    } else {
      writeText(path, serializeDataConfig(config));
    }
    created.push(path);
  }

  const enrichDoc = join(root, "docs", "data-enrichment.md");
  const status = writeFileIfAbsent(
    enrichDoc,
    [
      "# Data enrichment (client-owned)",
      "",
      "Raw/source data stays in the client's warehouse/database.",
      "HT Stack adds enrichment in a dedicated schema (see `.hts/data.yaml` → `schema_enrich`, default `HT_ENRICHED`).",
      "",
      "Do not copy tenant data into an HT Stack–owned warehouse.",
      "",
      "## Next",
      "",
      "1. Fill `.hts/data.yaml` pointers (account/host/database/schemas).",
      "2. Put credentials in `.hts/secrets.env` (see secrets.env.example).",
      "3. Add migrations/dbt/SQL that write only to `schema_enrich`.",
      "",
    ].join("\n"),
  );
  if (status === "created") created.push(enrichDoc);

  return { created, config: loadDataConfig(root) || config };
}

export function dataSecretEnvKeys(engine: DataEngine): string[] {
  switch (engine) {
    case "snowflake":
      return ["SNOWFLAKE_ACCOUNT", "SNOWFLAKE_USER", "SNOWFLAKE_PASSWORD", "SNOWFLAKE_PRIVATE_KEY"];
    case "postgres":
      return ["DATABASE_URL", "POSTGRES_URL", "PGPASSWORD"];
    case "bigquery":
      return ["GOOGLE_APPLICATION_CREDENTIALS", "BIGQUERY_PROJECT"];
    default:
      return ["DATA_API_URL", "DATA_API_TOKEN"];
  }
}
