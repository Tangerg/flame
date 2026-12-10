import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { projectDeclarationProtocols } from "./plugin-declarations.mjs";

test("projects the compiled protocol only onto manifest-selected declarations", async () => {
  const repository = await mkdtemp(join(tmpdir(), "flame-declarations-"));
  const write = async (path, text) => {
    const target = join(repository, path);
    await mkdir(dirname(target), { recursive: true });
    await writeFile(target, text);
    return target;
  };
  try {
    await write(
      "sdk/typescript/backend/src/protocol.generated.json",
      '{"constants":{"contractProtocol":"compiled-protocol"}}',
    );
    const resources = "plugins/provider/package";
    await write(
      join(resources, "plugin.json"),
      '{"extensions":{"io.github.tangerg.flame":{"declaration":"spec/release.json"}}}',
    );
    const source = `{
  "pointValues": [
    {
      "value": {
        "protocol": "point-policy",
        "amount": 9007199254740993.00
      }
    }
  ],
  "protocol": "old-protocol"
}
`;
    const declaration = await write(
      join(resources, "spec/release.json"),
      source,
    );
    const unrelated = await write(join(resources, "declaration.json"), source);
    await projectDeclarationProtocols(repository);
    assert.equal(
      await readFile(declaration, "utf8"),
      source.replace('"old-protocol"', '"compiled-protocol"'),
    );
    assert.equal(await readFile(unrelated, "utf8"), source);
  } finally {
    await rm(repository, { recursive: true, force: true });
  }
});
