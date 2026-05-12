import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import plugin from "./index.js";

function createFakeCrabbox() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "crabbox-plugin-"));
  const file = path.join(dir, "crabbox-fake.js");
  fs.writeFileSync(
    file,
    `#!/usr/bin/env node
const payload = { argv: process.argv.slice(2), env: { CRABBOX_TEST_VALUE: process.env.CRABBOX_TEST_VALUE } };
process.stdout.write(JSON.stringify(payload));
if (process.env.CRABBOX_FAKE_EXIT) process.exit(Number(process.env.CRABBOX_FAKE_EXIT));
`,
    "utf8",
  );
  fs.chmodSync(file, 0o755);
  return { dir, file };
}

function registerWithConfig(pluginConfig) {
  const tools = [];
  plugin.register({
    pluginConfig,
    registerTool(tool) {
      tools.push(tool);
    },
    logger: { info() {} },
  });
  return tools;
}

function getTool(tools, name) {
  const tool = tools.find((entry) => entry.name === name);
  assert.ok(tool, `expected ${name} to be registered`);
  return tool;
}

function parsePayload(result) {
  return JSON.parse(result.details.stdout);
}

test("registers the Crabbox tool surface", () => {
  const tools = registerWithConfig({});
  assert.deepEqual(
    tools.map((tool) => tool.name).sort(),
    [
      "crabbox_events",
      "crabbox_history",
      "crabbox_list",
      "crabbox_logs",
      "crabbox_results",
      "crabbox_run",
      "crabbox_status",
      "crabbox_stop",
      "crabbox_usage",
      "crabbox_warmup",
    ],
  );
});

test("crabbox_run executes the CLI without shell wrapping", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_run").execute("call-1", {
    id: "blue-lobster",
    command: ["go", "test", "./..."],
    env: { CRABBOX_TEST_VALUE: "present" },
  });
  assert.equal(result.details.code, 0);
  assert.deepEqual(JSON.parse(result.details.stdout).argv, [
    "run",
    "--id",
    "blue-lobster",
    "--",
    "go",
    "test",
    "./...",
  ]);
  assert.equal(JSON.parse(result.details.stdout).env.CRABBOX_TEST_VALUE, "present");
});

test("crabbox_run passes selected provider", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_run").execute("call-1", {
    id: "blue-lobster",
    provider: "namespace-devbox",
    command: ["go", "test", "./..."],
  });
  assert.equal(result.details.code, 0);
  assert.deepEqual(JSON.parse(result.details.stdout).argv, [
    "run",
    "--id",
    "blue-lobster",
    "--provider",
    "namespace-devbox",
    "--",
    "go",
    "test",
    "./...",
  ]);
});

test("crabbox_status includes optional flags", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_status").execute("call-1", {
    id: "cbx_123",
    wait: true,
    waitTimeout: "10m",
    json: true,
  });
  assert.deepEqual(JSON.parse(result.details.stdout).argv, [
    "status",
    "--id",
    "cbx_123",
    "--wait",
    "--wait-timeout",
    "10m",
    "--json",
  ]);
});

test("crabbox_history passes bounded read-only filters", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_history").execute("call-1", {
    lease: "cbx_123",
    owner: "alice@example.com",
    org: "example-org",
    state: "failed",
    limit: 25,
    json: true,
  });
  assert.deepEqual(parsePayload(result).argv, [
    "history",
    "--lease",
    "cbx_123",
    "--owner",
    "alice@example.com",
    "--org",
    "example-org",
    "--state",
    "failed",
    "--limit",
    "25",
    "--json",
  ]);
});

test("crabbox_history rejects limits above the documented command maximum", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  await assert.rejects(
    getTool(tools, "crabbox_history").execute("call-1", {
      limit: 501,
    }),
    /limit must be between 1 and 500/,
  );
});

test("crabbox_events passes run event paging flags", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_events").execute("call-1", {
    id: "run_123",
    after: 4,
    limit: 25,
    json: true,
  });
  assert.deepEqual(parsePayload(result).argv, [
    "events",
    "--id",
    "run_123",
    "--after",
    "4",
    "--limit",
    "25",
    "--json",
  ]);
});

test("crabbox_events rejects limits above the documented command maximum", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  await assert.rejects(
    getTool(tools, "crabbox_events").execute("call-1", {
      id: "run_123",
      limit: 501,
    }),
    /limit must be between 1 and 500/,
  );
});

test("crabbox_logs exposes formatted tool output", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_logs").execute("call-1", {
    id: "run_123",
    json: true,
  });
  assert.deepEqual(parsePayload(result).argv, ["logs", "--id", "run_123", "--json"]);
  assert.match(result.content[0].text, /^\$ .* logs --id run_123 --json/);
  assert.match(result.content[0].text, /stdout:\n\{"argv":/);
});

test("crabbox_results passes run id and JSON flag", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_results").execute("call-1", {
    id: "run_123",
    json: true,
  });
  assert.deepEqual(parsePayload(result).argv, ["results", "--id", "run_123", "--json"]);
});

test("crabbox_usage passes read-only usage filters", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file });
  const result = await getTool(tools, "crabbox_usage").execute("call-1", {
    scope: "org",
    user: "alice@example.com",
    org: "example-org",
    month: "2026-05",
    json: true,
  });
  assert.deepEqual(parsePayload(result).argv, [
    "usage",
    "--scope",
    "org",
    "--user",
    "alice@example.com",
    "--org",
    "example-org",
    "--month",
    "2026-05",
    "--json",
  ]);
});

test("disabled inspect tools fail before invoking crabbox", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file, allowInspect: false });
  await assert.rejects(
    getTool(tools, "crabbox_history").execute("call-1", {
      limit: 25,
    }),
    /disabled/,
  );
});

test("disabled run tool fails before invoking crabbox", async () => {
  const fake = createFakeCrabbox();
  const tools = registerWithConfig({ binary: fake.file, allowRun: false });
  await assert.rejects(
    getTool(tools, "crabbox_run").execute("call-1", {
      id: "blue-lobster",
      command: ["go", "test", "./..."],
    }),
    /disabled/,
  );
});

test("manifest declares the inspection tools and permission config", () => {
  const manifest = JSON.parse(fs.readFileSync(new URL("./openclaw.plugin.json", import.meta.url), "utf8"));
  assert.ok(manifest.contracts.tools.includes("crabbox_history"));
  assert.ok(manifest.contracts.tools.includes("crabbox_events"));
  assert.ok(manifest.contracts.tools.includes("crabbox_logs"));
  assert.ok(manifest.contracts.tools.includes("crabbox_results"));
  assert.ok(manifest.contracts.tools.includes("crabbox_usage"));
  assert.deepEqual(manifest.configSchema.properties.allowInspect, {
    type: "boolean",
    description: "Allow read-only Crabbox inspection tools.",
    default: true,
  });
});
