import { rolldown } from "rolldown";
import { literalImports } from "./imports.mjs";

// Only skip sources with no possible load. A Unicode escape can spell require.
const possibleRequest = /import|require|\\u/;

const packagedModules = {
  name: "flame-packaged-modules",
  moduleParsed({ id, code }) {
    if (
      code === null ||
      id.endsWith(".json") ||
      id.endsWith(".png") ||
      !possibleRequest.test(code)
    ) {
      return;
    }
    const lang = id.endsWith(".tsx")
      ? "tsx"
      : id.endsWith(".jsx")
        ? "jsx"
        : /\.[cm]?ts$/.test(id)
          ? "ts"
          : "js";
    literalImports(this.parse(code, { lang }), id);
  },
};

export function compile(options) {
  return rolldown({
    ...options,
    plugins: [...options.plugins, packagedModules],
    onwarn(warning, report) {
      if (
        warning.code === "UNRESOLVED_IMPORT" ||
        warning.code === "UNRESOLVED_ENTRY"
      ) {
        throw new Error(warning.message);
      }
      if (
        options.platform === "browser" &&
        warning.code === "MODULE_LEVEL_DIRECTIVE" &&
        warning.message.includes("use client")
      ) {
        return;
      }
      report(warning);
    },
  });
}
