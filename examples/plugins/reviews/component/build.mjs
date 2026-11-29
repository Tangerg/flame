import { join } from "node:path";
import { rolldown } from "rolldown";
import { buildDeclaredComponent } from "../../../../plugins/scripts/author-component.mjs";

await buildDeclaredComponent({
  project: join(import.meta.dirname, ".."),
  input: join(import.meta.dirname, "board.tsx"),
  compiler: rolldown,
});
