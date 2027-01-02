import { createHash } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";

import { folderDirection } from "./folder-direction.js";

// The cache key of ESLint holds the name and the version of a plugin, so the
// version is a hash of every source file of the plugin.
const hashSources = () => {
  const dir = new URL("./", import.meta.url);
  const hash = createHash("sha256");
  for (const name of readdirSync(dir).filter((file) => file.endsWith(".js")).sort()) {
    const source = readFileSync(new URL(name, dir));
    hash.update(`${name}\0${source.length}\0`).update(source);
  }
  return hash.digest("hex");
};

export default {
  meta: {
    name: "eslint-plugin-devflow",
    namespace: "devflow",
    version: hashSources(),
  },
  rules: { "folder-direction": folderDirection },
};
