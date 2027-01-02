import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { after, describe, it } from "node:test";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const eslint = join(here, "node_modules/eslint/bin/eslint.js");
const dirs = [];
after(() => {
  for (const dir of dirs) rmSync(dir, { recursive: true, force: true });
});

// A project with its own copy of the plugin, and one file that imports upward
// when `helper` is below `widgets`.
const project = () => {
  const dir = mkdtempSync(join(tmpdir(), "folder-direction-"));
  dirs.push(dir);
  cpSync(join(here, "../../package.json"), join(dir, "plugin/package.json"));
  for (const file of ["index.js", "folder-direction.js"]) {
    cpSync(join(here, "..", file), join(dir, "plugin/eslint", file));
  }
  mkdirSync(join(dir, "src/helper"), { recursive: true });
  writeFileSync(join(dir, "src/helper/a.js"), "import '../widgets/A';\n");
  return dir;
};

const configure = (dir, layers) =>
  writeFileSync(
    join(dir, "eslint.config.js"),
    `import devflow from "./plugin/eslint/index.js";

export default [
  {
    files: ["src/**/*.js"],
    plugins: { devflow },
    rules: {
      "devflow/folder-direction": [
        "error",
        {
          root: new URL("./src", import.meta.url).pathname,
          doc: "https://example.com/docs/layers",
          layers: ${JSON.stringify(layers)},
        },
      ],
    },
  },
];
`,
  );

const lint = (dir) => {
  const run = spawnSync(
    process.execPath,
    [eslint, "--cache", "--format", "json", "src"],
    { cwd: dir, encoding: "utf8" },
  );
  assert.ok(run.status === 0 || run.status === 1, run.stderr);
  return JSON.parse(run.stdout).flatMap((file) =>
    file.messages.map((message) => message.messageId),
  );
};

const widgets = { name: "widgets", paths: ["widgets"] };
const helper = { name: "helper", paths: ["helper"] };

describe("--cache", () => {
  it("lints again when the layers change", () => {
    const dir = project();
    configure(dir, [helper, widgets]);
    assert.deepEqual(lint(dir), []);
    configure(dir, [widgets, helper]);
    assert.deepEqual(lint(dir), ["upward"]);
  });

  it("lints again when only the code of the rule changes", () => {
    const dir = project();
    configure(dir, [widgets, helper]);
    assert.deepEqual(lint(dir), ["upward"]);
    const rule = join(dir, "plugin/eslint/folder-direction.js");
    const source = readFileSync(rule, "utf8");
    const changed = source.replace('report(node, "upward", {', 'report(node, "isolated", {');
    assert.notEqual(changed, source);
    writeFileSync(rule, changed);
    assert.deepEqual(lint(dir), ["isolated"]);
  });
});
