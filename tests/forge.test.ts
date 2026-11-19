import { describe, expect, test } from "bun:test";
import { parseRemoteUrl, forgeFromHost } from "../src/lib/forge.ts";

describe("forge remote parsing", () => {
  test("github ssh + https", () => {
    expect(parseRemoteUrl("git@github.com:acme/app.git")).toEqual({
      forge: "github",
      host: "github.com",
      owner: "acme",
      name: "app",
      url: "git@github.com:acme/app.git",
    });
    expect(parseRemoteUrl("https://github.com/acme/app.git").forge).toBe("github");
  });

  test("gitlab nested groups", () => {
    const r = parseRemoteUrl("git@gitlab.com:acme/platform/app.git");
    expect(r.forge).toBe("gitlab");
    expect(r.owner).toBe("acme/platform");
    expect(r.name).toBe("app");
  });

  test("bitbucket https", () => {
    const r = parseRemoteUrl("https://bitbucket.org/acme/app.git");
    expect(r.forge).toBe("bitbucket");
    expect(r.owner).toBe("acme");
    expect(r.name).toBe("app");
  });

  test("self-hosted gitlab host heuristic", () => {
    expect(forgeFromHost("gitlab.example.com")).toBe("gitlab");
  });
});
