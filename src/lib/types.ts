export type OutputMode = "text" | "json";

export type GlobalFlags = {
  json: boolean;
  headless: boolean;
  help: boolean;
  cwd: string;
  profile?: string;
};

/** Product layers. CLI ids match the brand, lowercase. */
export const KNOWN_MODULES = [
  "knowledge",
  "data",
  "lifecycle",
  // legacy / removed names
  "kb",
  "sdlc",
  "beads",
  "linear",
  "docs",
  "notion",
  "agents",
  "build",
  "app",
] as const;

export type ModuleName = (typeof KNOWN_MODULES)[number];

export const LEGACY_MODULES = new Map<ModuleName, ModuleName>([
  ["kb", "knowledge"],
  ["docs", "knowledge"],
  ["notion", "knowledge"],
  ["sdlc", "lifecycle"],
  ["beads", "lifecycle"],
  ["linear", "lifecycle"],
]);

/** Names that are no longer layers. */
export const REMOVED_MODULES = new Set<ModuleName>(["agents", "build", "app"]);

export const normalizeModules = (mods: ModuleName[]): ModuleName[] => [
  ...new Set(
    mods
      .filter((m) => !REMOVED_MODULES.has(m))
      .map((m) => LEGACY_MODULES.get(m) ?? m)
      .filter((m) => !REMOVED_MODULES.has(m)),
  ),
];

export function moduleEnabled(manifest: StackManifest | null, name: ModuleName): boolean {
  return Object.entries(manifest?.modules ?? {}).some(
    ([k, v]) => v?.enabled && (LEGACY_MODULES.get(k as ModuleName) ?? k) === name,
  );
}

export const PLANNED_MODULES = new Set<ModuleName>([]);

export const HARNESSES = ["cursor", "claude", "codex", "t3"] as const;
export type HarnessName = (typeof HARNESSES)[number];

export const ENGAGEMENT_SHAPES = ["existing", "discovery", "greenfield"] as const;
export type EngagementShape = (typeof ENGAGEMENT_SHAPES)[number];

export type StackManifest = {
  version: 1;
  product: "ht-stack";
  modules: Partial<Record<ModuleName, { enabled: boolean; notes?: string }>>;
  createdAt: string;
  updatedAt: string;
};

export type CommandResult = {
  ok: boolean;
  command: string;
  message: string;
  data?: unknown;
  next?: string[];
  warnings?: string[];
  hint?: string;
};
