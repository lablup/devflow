import assert from "node:assert/strict";
import { resolve } from "node:path";
import { describe, it } from "node:test";

import { Linter, RuleTester } from "eslint";
import tseslint from "typescript-eslint";

import plugin from "../index.js";

RuleTester.describe = describe;
RuleTester.it = it;
RuleTester.itOnly = it.only;

const rule = plugin.rules["folder-direction"];
const ruleTester = new RuleTester({
  languageOptions: { parser: tseslint.parser },
});
const doc = "https://example.com/docs/layers";

const casesOf = (options) => {
  const at = (file, code) => ({
    code,
    filename: resolve(options.root, file),
    options: [options],
  });
  const fails = (file, code, ...messageIds) => ({
    ...at(file, code),
    errors: messageIds.map((messageId) => ({ messageId })),
  });
  return { at, fails };
};

const appOptions = {
  root: resolve("/example/app/src"),
  doc,
  layers: [
    {
      name: "entry files",
      paths: ["main.tsx", "routes.tsx", "widgets/Providers.tsx"],
    },
    { name: "screens", paths: ["screens"] },
    { name: "widgets", paths: ["widgets", "skin"] },
    { name: "hooks", paths: ["hooks"] },
    { name: "helper", paths: ["helper", "lib"] },
    {
      name: "base files",
      paths: ["store.ts", "types", "ambient.d.ts", "__generated__"],
    },
  ],
  aliases: { src: "" },
  exclude: [
    "\\.(test|stories)\\.tsx?$",
    "(^|/)__tests?__(/|$)",
    "^setupTests(\\.ts)?$",
  ],
  pageEntry: {
    pattern: "^screens/([^/]+)/\\1$",
    layers: ["widgets", "hooks", "helper"],
  },
  folderOrder: {
    scope: "^screens/[^/]+/",
    folders: ["widgets", "hooks", "helper"],
  },
};
const app = casesOf(appOptions);

ruleTester.run("folder-direction in an application", rule, {
  valid: [
    app.at("widgets/A.tsx", "import x from '../hooks/useX'"),
    app.at("widgets/A.tsx", "import x from './B'"),
    app.at("hooks/useX.ts", "import x from '../types/x'"),
    app.at("helper/a.ts", "import x from 'example-ui'"),
    app.at("helper/a.ts", "import x from '../../assets/theme.json'"),
    app.at("helper/a.ts", "import x from '../widgets/A.css'"),
    // Page entry files.
    app.at("helper/a.ts", "import x from '../screens/Foo/Foo'"),
    app.at("hooks/useX.ts", "import x from 'src/screens/Foo/Foo.tsx'"),
    app.at("widgets/A.tsx", "import('../screens/Foo/Foo')"),
    // Entry files may import every layer.
    app.at("widgets/Providers.tsx", "import x from '../screens/Foo/widgets/A'"),
    app.at("routes.tsx", "import x from './widgets/Providers'"),
    // Excluded files, as importer and as target.
    app.at("helper/a.test.ts", "import x from '../widgets/A'"),
    app.at("hooks/useX.stories.tsx", "import x from '../widgets/A'"),
    app.at("setupTests.ts", "import x from './widgets/A'"),
    app.at("helper/__tests__/a.ts", "import x from '../../widgets/A'"),
    app.at("helper/a.ts", "import x from '../__test__/x'"),
    // The order inside one page folder.
    app.at("screens/Foo/Foo.tsx", "import x from './widgets/A'"),
    app.at("screens/Foo/widgets/A.tsx", "import x from '../hooks/useX'"),
    app.at("screens/Foo/hooks/useX.ts", "import x from '../helper/a'"),
    app.at("screens/Foo/widgets/A.tsx", "import x from '../Foo'"),
    app.at("screens/Foo/helper/a.ts", "import x from '../../Bar/widgets/A'"),
    // `require` that is not a literal names no file.
    app.at("helper/a.ts", "require(name)"),
    // A file outside the root is not checked.
    app.at("../scripts/a.ts", "import x from '../src/widgets/A'"),
  ],
  invalid: [
    app.fails("helper/a.ts", "import x from '../widgets/A'", "upward"),
    app.fails("helper/a.ts", "import type x from '../widgets/A'", "upward"),
    app.fails("helper/a.ts", "import('../widgets/A')", "upward"),
    app.fails("helper/a.ts", "import(`src/widgets/A`)", "upward"),
    app.fails("helper/a.ts", "type A = import('../widgets/A').A", "upward"),
    app.fails("helper/a.ts", "import A = require('../widgets/A')", "upward"),
    app.fails("helper/a.ts", "export * from '../hooks/useX'", "upward"),
    app.fails("helper/a.ts", "export { x } from '../hooks'", "upward"),
    app.fails("helper/a.ts", "require('../widgets/A')", "upward"),
    app.fails("lib/a.ts", "import x from '../hooks/useX'", "upward"),
    app.fails("types/a.ts", "import x from '../helper/a'", "upward"),
    // A base file has no page entry exception.
    app.fails("types/a.ts", "import x from '../screens/Foo/Foo'", "upward"),
    app.fails(
      "widgets/A.tsx",
      "import x from '../screens/Foo/widgets/B'",
      "upward",
    ),
    app.fails("widgets/A.tsx", "import x from './Providers'", "upward"),
    app.fails("widgets/A.tsx", "import x from '../main'", "upward"),
    app.fails(
      "screens/Foo/helper/a.ts",
      "import x from '../hooks/useX'",
      "folderOrder",
    ),
    app.fails(
      "screens/Foo/hooks/useX.ts",
      "import x from '../widgets/A'",
      "folderOrder",
    ),
    // Paths the table does not list.
    app.fails("helper/a.ts", "import x from '../newfolder/a'", "unknownPath"),
    app.fails("widgets/A.tsx", "import x from '..'", "unknownPath"),
    app.fails("newfile.ts", "export const a = 1", "unknownPath"),
  ],
});

const library = casesOf({
  root: resolve("/example/library/src"),
  doc,
  layers: [
    { name: "package entry", paths: ["index.ts"] },
    { name: "components", paths: ["components"] },
    { name: "shim", paths: ["shim"] },
    { name: "hooks", paths: ["hooks"] },
    { name: "helper", paths: ["helper"] },
    { name: "base folders", paths: ["locale", "theme", "__generated__"] },
  ],
  aliases: { "example-ui": "", "example-ui/dist": "" },
  exclude: ["\\.(test|stories)\\.tsx?$", "^(tests|docs)(/|$)"],
  packageEntry: "index.ts",
});

ruleTester.run("folder-direction in a library", rule, {
  valid: [
    library.at("index.ts", "export * from './components'"),
    library.at("index.ts", "export * from './tests'"),
    library.at("components/A.tsx", "import x from '.'"),
    library.at("components/A.tsx", "import x from './index'"),
    library.at("components/parts/A.tsx", "import x from '..'"),
    library.at("components/A.tsx", "import x from '../shim'"),
    library.at("components/A.tsx", "import x from './__generated__/A.query'"),
    library.at("hooks/useX.ts", "import x from 'example-ui/theme'"),
    library.at("components/A.stories.tsx", "import x from '../index'"),
    library.at("tests/a.ts", "import x from '../index'"),
    library.at("docs/a.ts", "import x from '../components/A'"),
  ],
  invalid: [
    library.fails("components/A.tsx", "import x from '../index'", "packageEntry"),
    library.fails("components/A.tsx", "import x from '..'", "packageEntry"),
    library.fails(
      "components/Table/A.tsx",
      "import type x from '../../index.ts'",
      "packageEntry",
    ),
    library.fails(
      "components/A.tsx",
      "import x from 'example-ui'",
      "packageEntry",
    ),
    library.fails(
      "helper/a.ts",
      "import x from 'example-ui/dist/components/A'",
      "upward",
    ),
    library.fails("shim/a.tsx", "import x from '../components/A'", "upward"),
    library.fails("hooks/useX.ts", "import x from '../shim'", "upward"),
    library.fails("locale/a.ts", "import x from '../helper/a'", "upward"),
    library.fails("components/A.tsx", "import x from '../new/a'", "unknownPath"),
  ],
});

const isolated = casesOf({
  root: resolve("/example/app/src"),
  doc,
  layers: [
    { name: "screens", paths: ["screens"], isolated: true },
    {
      name: "features",
      paths: ["features", "plugins", "shell.tsx"],
      isolated: true,
    },
    { name: "helper", paths: ["helper"] },
  ],
  aliases: { src: "" },
});

ruleTester.run("folder-direction with an isolated layer", rule, {
  valid: [
    isolated.at("screens/Foo/Foo.tsx", "import x from './parts/A'"),
    isolated.at("screens/Foo/parts/A.tsx", "import x from '../../Foo'"),
    isolated.at("screens/Foo/parts/A.tsx", "import x from '..'"),
    // A file and the folder of the same name are one unit.
    isolated.at("screens/Foo.tsx", "import x from './Foo/parts/A'"),
    // The path itself and its index file are one unit.
    isolated.at("screens/index.ts", "import x from '.'"),
    isolated.at("screens/Foo.tsx", "import x from '../helper/a'"),
    isolated.at("screens/Foo.tsx", "import x from '../features/a'"),
    // A layer that is not isolated.
    isolated.at("helper/a/x.ts", "import x from '../b/y'"),
  ],
  invalid: [
    isolated.fails("screens/Foo/Foo.tsx", "import x from '../Bar/Bar'", "isolated"),
    isolated.fails("screens/Foo.tsx", "import x from './Bar'", "isolated"),
    isolated.fails("screens/Foo.tsx", "import x from 'src/screens'", "isolated"),
    isolated.fails("screens/index.ts", "export * from './Foo'", "isolated"),
    // Between the paths of one layer.
    isolated.fails("features/a/x.ts", "import x from '../../plugins/a'", "isolated"),
    // A listed file is a unit of its own.
    isolated.fails("shell.tsx", "import x from './features/a'", "isolated"),
    isolated.fails("features/a.ts", "import x from '../shell'", "isolated"),
  ],
});

const listed = casesOf({
  ...appOptions,
  layers: appOptions.layers.map((layer) =>
    layer.name === "screens" ? { ...layer, isolated: true } : layer,
  ),
  packageEntry: "types/public.ts",
  violations: [
    { from: "helper/a", to: "widgets/A", reason: "upward" },
    { from: "helper/b.ts", to: "widgets/Table/index.ts", reason: "a folder index" },
    { from: "screens/Foo/hooks/useX.ts", to: "screens/Foo/widgets/A.tsx", reason: "order" },
    { from: "screens/Foo/Foo.tsx", to: "screens/Bar/Bar.tsx", reason: "isolated" },
    { from: "helper/a.ts", to: "types/public.ts", reason: "package entry" },
    { from: "helper/a.ts", to: "newfolder/a.ts", reason: "not in a layer" },
    { from: "newfile.ts", to: "helper/a.ts", reason: "not in a layer" },
  ],
});

ruleTester.run("folder-direction with listed violations", rule, {
  valid: [
    listed.at("helper/a.ts", "import x from '../widgets/A'"),
    listed.at("helper/a.ts", "import x from 'src/widgets/A.tsx'"),
    listed.at("helper/b.ts", "import x from '../widgets/Table'"),
    listed.at("screens/Foo/hooks/useX.ts", "import x from '../widgets/A'"),
    listed.at("screens/Foo/Foo.tsx", "import x from '../Bar/Bar'"),
    listed.at("helper/a.ts", "import x from '../types/public'"),
  ],
  invalid: [
    // Another file of the same folders.
    listed.fails("helper/c.ts", "import x from '../widgets/A'", "upward"),
    // The entry `helper/a` names a file, not the index file of the folder.
    listed.fails("helper/a/index.ts", "import x from '../../widgets/A'", "upward"),
    listed.fails("helper/a.ts", "import x from '../widgets/B'", "upward"),
    listed.fails("helper/b.ts", "import x from '../widgets/Table/Row'", "upward"),
    listed.fails(
      "screens/Foo/Foo.tsx",
      "import x from '../Bar/widgets/A'",
      "isolated",
    ),
    listed.fails("helper/c.ts", "import x from '../types/public'", "packageEntry"),
    // A file in no layer cannot be listed.
    listed.fails("helper/a.ts", "import x from '../newfolder/a'", "unknownPath"),
    listed.fails("newfile.ts", "import x from './helper/a'", "unknownPath"),
  ],
});

const lint = (options, file, code) =>
  new Linter({ cwd: "/example/app" }).verify(
    code,
    [
      {
        files: ["**/*.ts"],
        plugins: { devflow: plugin },
        rules: { "devflow/folder-direction": ["error", options] },
      },
    ],
    { filename: resolve(options.root, file) },
  );

describe("messages", () => {
  it("show the address of the document", () => {
    for (const [file, code] of [
      ["helper/a.ts", "import x from '../widgets/A'"],
      ["newfile.ts", "export const a = 1"],
    ]) {
      const [message] = lint(appOptions, file, code);
      assert.equal(message.ruleId, "devflow/folder-direction");
      assert.ok(message.message.includes(doc), message.message);
    }
  });
});

describe("options", () => {
  const invalid = {
    "no doc": { doc: undefined },
    "an empty doc": { doc: "" },
    "a violation without a reason": {
      violations: [{ from: "a.ts", to: "b.ts" }],
    },
    "a blank reason": {
      violations: [{ from: "a.ts", to: "b.ts", reason: " " }],
    },
    "a folder with a trailing slash": {
      violations: [{ from: "helper/", to: "b.ts", reason: "x" }],
    },
    "a glob": {
      violations: [{ from: "a.ts", to: "widgets/**", reason: "x" }],
    },
  };
  for (const [name, change] of Object.entries(invalid)) {
    it(`rejects ${name}`, () => {
      const options = JSON.parse(JSON.stringify({ ...appOptions, ...change }));
      assert.throws(() => lint(options, "helper/a.ts", ""), /devflow/);
    });
  }
});
