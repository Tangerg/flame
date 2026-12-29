import { mkdir, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { LIMITS } from "../contracts/limits";
import type { PrivateDirectory } from "./confinement";
import { within } from "./engine-installation";
import { verifyOfficePackage } from "./office-package";
import release from "./office-release.json";
import { refusal } from "./refusal";

// DisableActiveContent stays unset: it blanks every chart, and admission already
// refuses the active payloads it would block.
const PROFILE = `<?xml version="1.0" encoding="UTF-8"?>
<oor:items xmlns:oor="http://openoffice.org/2001/registry">
<item oor:path="/org.openoffice.Office.Common/Security/Scripting">
<prop oor:name="DisableMacrosExecution" oor:op="fuse"><value>true</value></prop>
</item>
<item oor:path="/org.openoffice.Office.Calc/Content/Update">
<prop oor:name="Link" oor:op="fuse"><value>1</value></prop>
</item>
<item oor:path="/org.openoffice.Office.Calc/Formula/Load">
<prop oor:name="OOXMLRecalcMode" oor:op="fuse"><value>0</value></prop>
</item>
</oor:items>`;

/** Converts documents with the system office suite or the verified macOS worker. */
export class Office {
  readonly name = "office";
  readonly executable: string;
  readonly identity?: { name: string; version: string };
  readonly recalculation =
    "OOXMLRecalcMode=0 (always on load) in a private LibreOffice profile";
  readonly #program?: string;

  private constructor(
    executable: string,
    kit?: { program: string; version: string },
  ) {
    this.executable = executable;
    if (kit) {
      this.#program = kit.program;
      this.identity = { name: "LibreOffice", version: kit.version };
    }
  }

  static async load(
    executable: string,
    roots: readonly string[],
    signal: AbortSignal,
  ): Promise<Office> {
    if (process.platform !== "darwin") return new Office(executable);
    const target =
      release.targets[process.arch as keyof typeof release.targets];
    if (!target) {
      throw refusal(
        "engine_unavailable",
        "The macOS Office toolchain is unavailable for this architecture.",
      );
    }
    const root = dirname(dirname(executable));
    try {
      if (!roots.some((admitted) => within(admitted, root))) {
        throw new Error("Office installation root is not admitted");
      }
      const kit = await verifyOfficePackage(
        root,
        target.manifestSha256,
        "worker",
        signal,
      );
      if (join(root, kit.executable) !== executable) {
        throw new Error("invalid Office worker path");
      }
      return new Office(executable, kit);
    } catch {
      signal.throwIfAborted();
      throw refusal(
        "engine_configuration",
        "macOS requires the verified LibreOfficeKit installation produced by the Deliverables scripts/office-toolchain.mjs, with its entire directory admitted as a tool installation root.",
      );
    }
  }

  async prepareConversion(
    directory: PrivateDirectory,
    source: string,
    format: "pdf" | "xlsx",
  ): Promise<{ arguments: string[]; outputPath: string }> {
    const profile = join(directory.home, "libreoffice");
    await mkdir(profile, { mode: 0o700 });
    await mkdir(join(profile, "user"), { mode: 0o700 });
    await writeFile(
      join(profile, "user", "registrymodifications.xcu"),
      PROFILE,
      {
        mode: 0o600,
        flag: "wx",
      },
    );
    const outputPath = join(directory.output, `source.${format}`);
    if (this.#program) {
      return {
        outputPath,
        arguments: [
          "--program-directory",
          this.#program,
          "--input-path",
          source,
          "--output-path",
          outputPath,
          "--profile-directory",
          profile,
          "--max-output-bytes",
          String(LIMITS.fileBytes),
          // Keep embedded images at print resolution; page previews have their own bounds.
          "--max-image-resolution",
          "300",
          "--format",
          format,
        ],
      };
    }
    return {
      outputPath,
      arguments: [
        `-env:UserInstallation=${pathToFileURL(profile).href}`,
        "--headless",
        "--invisible",
        "--nodefault",
        "--nolockcheck",
        "--norestore",
        "--convert-to",
        format === "xlsx" ? "xlsx:Calc MS Excel 2007 XML" : format,
        "--outdir",
        directory.output,
        source,
      ],
    };
  }

  verify(stdout: string): void {
    if (!this.#program) return;
    try {
      const response: unknown = JSON.parse(stdout);
      if (
        !response ||
        typeof response !== "object" ||
        !("ok" in response) ||
        response.ok !== true
      ) {
        throw new Error("unsuccessful conversion response");
      }
    } catch {
      throw refusal(
        "engine_output_invalid",
        "LibreOfficeKit did not confirm the conversion.",
      );
    }
  }
}
