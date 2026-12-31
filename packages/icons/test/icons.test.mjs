import { test } from "node:test";
import assert from "node:assert/strict";
import { rolldown } from "rolldown";
import { icons } from "@flame/icons/catalog";
import { readSvg } from "../scripts/svg.mjs";

test("source parser refuses unsupported or unsafe SVG features", () => {
  const root =
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round">';
  for (const drawing of [
    "<script/>",
    '<path d="M0 0" onclick="run()"/>',
    '<path d="M0 0"/><image/>',
    '<path d="M0 0" stroke-width="NaN"/>',
    '<path d="M0 0" fill="red"/>',
    '<path d="M0 0" fill="url(#paint)"/>',
    '<path d="&quot;"/>',
  ]) {
    assert.throws(() => readSvg(`${root}${drawing}</svg>`, 16, "test.svg"));
  }
});

test("one named import excludes unrelated drawings and the catalog", async () => {
  const bundle = await rolldown({
    input: "single-icon",
    external: ["react"],
    plugins: [
      {
        name: "single-icon",
        resolveId: (id) => (id === "single-icon" ? id : null),
        load: (id) =>
          id === "single-icon"
            ? 'export { BellOff } from "@flame/icons/react";'
            : null,
      },
    ],
  });
  try {
    const { output } = await bundle.generate({ format: "esm" });
    const code = output.map((chunk) => chunk.code ?? "").join("\n");
    assert.ok(code.includes('"BellOff"'));
    for (const icon of icons.filter((icon) => icon.component !== "BellOff")) {
      assert.ok(!code.includes(`"${icon.component}"`));
    }
    assert.ok(!code.includes("notification"));
  } finally {
    await bundle.close();
  }
});
