import { resolve } from "node:path";
import { buildBackend } from "@flame/plugin-build/backend";

const [input, directory] = process.argv.slice(2);
await buildBackend({
  project: resolve(import.meta.dirname, "../../../.."),
  input: resolve(input),
  directory,
});
