/** Two-level `section:\n  key: "value"` YAML used by .hts/*.yaml and .beads/config.local.yaml. */

type Sections = Record<string, Record<string, string>>;

export function parseSections(raw: string): { sections: Sections; understood: boolean } {
  const sections: Sections = {};
  let current: string | null = null;
  let understood = true;
  for (const line of raw.split("\n")) {
    if (!line.trim() || line.trim().startsWith("#")) continue;
    const sec = /^([A-Za-z0-9_]+):\s*$/.exec(line);
    const kv = /^\s{2}([A-Za-z0-9_.]+):\s*(.*?)\s*$/.exec(line);
    if (sec) {
      current = sec[1];
      sections[current] ??= {};
    } else if (kv && current) {
      sections[current][kv[1]] = kv[2].replace(/^["']|["']$/g, "");
    } else if (!/^[A-Za-z0-9_]+:\s*\S/.test(line)) {
      understood = false;
    }
  }
  return { sections, understood };
}

export function serializeSections(header: string, sections: Sections, opts: { keepEmpty?: boolean } = {}): string {
  const lines = [header];
  for (const [name, kv] of Object.entries(sections)) {
    const entries = Object.entries(kv).filter(([, v]) => opts.keepEmpty || v);
    if (!entries.length) continue;
    lines.push(`${name}:`);
    for (const [k, v] of entries) lines.push(`  ${k}: ${JSON.stringify(v)}`);
  }
  lines.push("");
  return lines.join("\n");
}

