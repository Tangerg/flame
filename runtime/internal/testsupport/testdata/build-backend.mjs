import { buildBackend } from "@flame/plugin-build/backend";

const [input, directory] = process.argv.slice(2);
await buildBackend({ input, directory });
