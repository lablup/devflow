# ESLint plugin

`eslint-plugin-devflow` has one rule, `devflow/folder-direction`: a file imports only its own layer and the layers below it.

## Install

The package is not on the npm registry: do not install it by its name alone, install it from the git address of this repository pinned to a commit.

```sh
npm install --save-dev "github:lablup/devflow#<commit>"
pnpm add --save-dev "github:lablup/devflow#<commit>"
```

In a pnpm workspace, add `--filter <package>`, or `-w` for the root. The dependency is listed as `eslint-plugin-devflow`. It needs ESLint 10.

## Configuration

```js
import devflow from "eslint-plugin-devflow";
import { fileURLToPath } from "node:url";

export default [
  {
    files: ["src/**/*.{ts,tsx}"],
    plugins: { devflow },
    rules: {
      "devflow/folder-direction": [
        "error",
        {
          root: fileURLToPath(new URL("./src", import.meta.url)),
          doc: "https://example.com/docs/layers",
          layers: [
            { name: "entry files", paths: ["main.tsx"] },
            { name: "pages", paths: ["pages"], isolated: true },
            { name: "components", paths: ["components"] },
            { name: "helper", paths: ["helper", "lib"] },
          ],
          aliases: { src: "" },
          exclude: ["\\.test\\.tsx?$"],
        },
      ],
    },
  },
];
```

A TypeScript file needs the TypeScript parser, for example from `typescript-eslint`.

## Options

| Option | Content |
|---|---|
| `root` | required. Absolute path of the folder the layers describe. Files outside it are not checked |
| `doc` | required. Address of the document about the layers, shown in every message |
| `layers` | required. `{name, paths, isolated}`, highest layer first. A path is a file or a folder under `root`; the longest one that matches wins |
| `aliases` | import prefix to the path under `root` it stands for. Other non-relative imports are not checked |
| `exclude` | regular expressions on the path under `root`. A matching file is not checked, and neither is an import of one |
| `pageEntry` | `{pattern, layers}`. The listed layers may import a higher layer's file whose path without extension matches `pattern` |
| `folderOrder` | `{scope, folders}`. Inside a folder that `scope` matches, `folders` import only the folders after them |
| `packageEntry` | a file that no other file under `root` imports |
| `violations` | imports that exist already, see below |

Every linted file and every import under `root` has to be in a layer. Imports of style sheets, JSON, images and Markdown are not checked.

### `isolated`

The units of an `isolated` layer do not import each other. A unit is a folder or a file, without its extension, directly under a path of the layer. The path itself and its `index` file are the unit `index`. A path that names a file is one unit. Units of different paths of the layer are different units.

### `violations`

```js
violations: [
  { from: "helper/date.ts", to: "components/Calendar.tsx", reason: "moves with the date picker" },
],
```

`from` and `to` are one file each, relative to `root`, with or without the extension. A folder or a glob does not cover the files in it. `reason` is required.

An import does not tell `Table.tsx` from `Table/index.ts`, so a `to` of `Table` or `Table/index.ts` covers both. A `from` of `Table` does not cover `Table/index.ts`.

A listed import is not reported, whether it goes to a higher layer, breaks `folderOrder`, crosses `isolated` or imports `packageEntry`. A file in no layer is reported even when listed. An entry that no longer matches an import is not reported.

## Cache

`eslint --cache` keys a result on the configuration and on the name and version of each plugin. The version of this plugin is a hash of its source files, so a change of the rule or of the layers lints the files again.

## Tests

```sh
cd eslint/test
pnpm install
node --test
```
