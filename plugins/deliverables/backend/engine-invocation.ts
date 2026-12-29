import { Refusal } from "@flame/backend-sdk";
import { rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { ASSET_MIME } from "../contracts/media";
import { LIMITS } from "../contracts/limits";
import { FORMATS, type Format } from "../contracts/content";
import type {
  Check,
  EngineRenderReport,
  Recalculation,
} from "../contracts/evidence";
import {
  confinedPlan,
  SYSTEM_ROOTS,
  type PrivateDirectory,
} from "./confinement";
import { runProcess } from "./process";
import { Office } from "./office";
import {
  type Configuration,
  type Tool,
  installedExecutable,
  requireTessdata,
} from "./engine-installation";
import {
  type RenderFile,
  pageCount,
  pdf,
  png,
  readOutput,
  textChecks,
} from "./engine-output";
import { refusal } from "./refusal";

type Program = { name: Exclude<Tool, "office">; executable: string };

export class RenderInvocation {
  readonly #roots: string[];

  constructor(
    private readonly platform: "darwin" | "linux",
    private readonly configuration: Configuration,
    private readonly directory: PrivateDirectory,
    private readonly input: Uint8Array,
    private readonly signal: AbortSignal,
  ) {
    this.#roots = [...SYSTEM_ROOTS[platform], ...configuration.roots];
  }

  async #program(name: Program["name"]): Promise<Program> {
    this.signal.throwIfAborted();
    const executable = await installedExecutable(
      name,
      this.configuration,
      this.#roots,
    );
    return { name, executable };
  }

  async #office(): Promise<Office> {
    this.signal.throwIfAborted();
    const path = await installedExecutable(
      "office",
      this.configuration,
      this.#roots,
    );
    return Office.load(path, this.#roots, this.signal);
  }

  async render(
    format: Format,
  ): Promise<{ report: EngineRenderReport; files: RenderFile[] }> {
    const { input, directory } = this;
    if (!FORMATS.includes(format)) {
      throw refusal(
        "engine_format",
        "The requested rendering format is unsupported.",
      );
    }
    const office = format === "pdf" ? undefined : await this.#office();
    const pdfinfo = await this.#program("pdfinfo");
    const pdftoppm = await this.#program("pdftoppm");
    const pdftotext = this.configuration.tools.pdftotext
      ? await this.#program("pdftotext")
      : undefined;
    const source = join(directory.input, `source.${format}`);
    await writeFile(source, input, { flag: "wx", mode: 0o600 });
    const engines: EngineRenderReport["engines"] = [];
    if (office) engines.push(await this.#version(office));
    engines.push(await this.#version(pdfinfo));
    engines.push(await this.#version(pdftoppm));
    let pdfBytes = input;
    let inputPDF = source;
    if (office) {
      const outputPath = await this.#convert(office, source, "pdf");
      pdfBytes = await readOutput(outputPath, LIMITS.fileBytes);
      inputPDF = join(directory.input, "rendered.pdf");
      await writeFile(inputPDF, pdfBytes, { flag: "wx", mode: 0o600 });
    }
    pdf(pdfBytes);
    const info = await this.#command(pdfinfo, [inputPDF]);
    const count = pageCount(info.stdout);
    const { previews, remainingBytes } = await this.#previews(
      pdftoppm,
      inputPDF,
      count,
      LIMITS.renderBytes - pdfBytes.byteLength,
    );
    const checks: Check[] = [
      {
        code: "rendered_pages",
        severity: "info",
        message: `Poppler produced ${count} page previews from the actual rendered PDF.`,
      },
      {
        code: "visual_review_required",
        severity: "warning",
        message:
          "Page appearance, clipping, font substitution and semantic correctness require explicit review of these exact previews.",
      },
    ];
    let extraction = { text: "", truncated: false };
    if (pdftotext) {
      engines.push(await this.#version(pdftotext));
      extraction = await this.#extractText(
        pdftotext,
        inputPDF,
        count,
        remainingBytes,
      );
    }
    if (format === "pdf" && pdftotext && !extraction.truncated) {
      extraction = await this.#extractScans(
        previews,
        extraction.text,
        engines,
        checks,
      );
    } else if (!pdftotext) {
      checks.push({
        code: "text_unavailable",
        severity: "warning",
        message:
          "Text extraction was not performed because its tool is not configured.",
      });
    }
    if (pdftotext) {
      checks.push(...textChecks(extraction.text, extraction.truncated));
    }
    return {
      report: {
        platform: this.platform,
        engines,
        pages: previews.map(({ filename }, index) => ({
          number: index + 1,
          filename,
        })),
        checks,
        extractedText: extraction.text,
        fontStatus: "unverified",
      },
      files: [
        { filename: "rendered.pdf", mime: ASSET_MIME.pdf, bytes: pdfBytes },
        ...previews,
      ],
    };
  }

  async recalculate(): Promise<{
    bytes: Uint8Array;
    report: Recalculation;
  }> {
    const { input, directory } = this;
    const office = await this.#office();
    const engine = await this.#version(office);
    const source = join(directory.input, "source.xlsx");
    await writeFile(source, input, { flag: "wx", mode: 0o600 });
    const outputPath = await this.#convert(office, source, "xlsx");
    const output = await readOutput(outputPath, LIMITS.fileBytes);
    if (output[0] !== 0x50 || output[1] !== 0x4b) {
      throw refusal(
        "engine_output_invalid",
        "LibreOffice did not produce an XLSX package.",
      );
    }
    return {
      bytes: output,
      report: {
        platform: this.platform,
        engines: [engine],
        recalculation: office.recalculation,
        externalLinks: "disabled",
        checks: [
          {
            code: "formula_inspection_required",
            severity: "warning",
            message:
              "Inspect the resulting workbook for missing caches and formula errors. LibreOffice conversion can change unsupported workbook features.",
          },
        ],
      },
    };
  }

  async #command(
    tool: Office | Program,
    args: string[],
    maximumFileBytes: number = LIMITS.fileBytes,
  ) {
    if (maximumFileBytes < 1) {
      throw refusal(
        "engine_output_limit",
        "The rendered assets exceeded their aggregate byte limit.",
      );
    }
    const plan = confinedPlan(
      this.platform,
      this.directory,
      this.configuration.roots,
      tool.executable,
      args,
      {
        memoryBytes: LIMITS.processMemoryBytes,
        cpuSeconds: Math.ceil(LIMITS.processMs / 1000),
        maximumFileBytes,
        writable: true,
      },
      tool.name === "office"
        ? {
            SAL_USE_VCLPLUGIN: "svp",
            SAL_DISABLE_OPENCL: "1",
            // The shared pool must not grow with the host's CPU count.
            MAX_CONCURRENCY: String(LIMITS.processConcurrency),
          }
        : undefined,
    );
    try {
      return await runProcess(plan, this.signal);
    } catch (cause) {
      if (
        cause === this.signal.reason &&
        cause instanceof Refusal &&
        cause.code === "engine_timeout"
      ) {
        throw refusal(
          "engine_timeout",
          `the rendering deadline expired while running ${tool.name}`,
        );
      }
      throw cause;
    }
  }

  async #version(
    tool: Office | Program,
  ): Promise<{ name: string; version: string }> {
    if (tool.name === "office" && tool.identity) return tool.identity;
    const output = await this.#command(
      tool,
      tool.name === "office" || tool.name === "tesseract"
        ? ["--version"]
        : ["-v"],
    );
    const version = `${output.stdout}\n${output.stderr}`
      .split(/\r?\n/u)
      .map((line) => line.trim())
      .find(Boolean);
    if (!version || version.length > 512) {
      throw refusal(
        "engine_version",
        "The confined tool did not report a bounded version identity.",
      );
    }
    return {
      name:
        tool.name === "office"
          ? "LibreOffice"
          : tool.name === "tesseract"
            ? "Tesseract"
            : `Poppler ${tool.name}`,
      version,
    };
  }

  async #previews(
    pdftoppm: Program,
    inputPDF: string,
    count: number,
    remainingBytes: number,
  ) {
    const previews: RenderFile[] = [];
    const prefix = join(this.directory.output, "page");
    const digits = String(count).length;
    while (previews.length < count) {
      this.signal.throwIfAborted();
      // The sandbox limits each file. Admit only as many pages as can fit
      // even when every preview reaches its limit.
      const maximum = Math.min(LIMITS.previewFileBytes, remainingBytes);
      const capacity = Math.max(
        1,
        Math.floor(remainingBytes / LIMITS.previewFileBytes),
      );
      const first = previews.length + 1;
      const last = Math.min(count, first + capacity - 1);
      await this.#command(
        pdftoppm,
        [
          "-f",
          String(first),
          "-l",
          String(last),
          "-scale-to",
          String(LIMITS.previewPixels),
          "-png",
          inputPDF,
          prefix,
        ],
        maximum,
      );
      for (let number = first; number <= last; number++) {
        this.signal.throwIfAborted();
        const path = `${prefix}-${String(number).padStart(digits, "0")}.png`;
        const bytes = await readOutput(path, maximum);
        png(bytes);
        await rm(path);
        previews.push({
          filename: `page-${String(number).padStart(4, "0")}.png`,
          mime: ASSET_MIME.png,
          bytes,
        });
        remainingBytes -= bytes.byteLength;
      }
    }
    return { previews, remainingBytes };
  }

  async #extractScans(
    previews: readonly RenderFile[],
    embeddedText: string,
    engines: EngineRenderReport["engines"],
    checks: Check[],
  ): Promise<{ text: string; truncated: boolean }> {
    const source = embeddedText.split("\f");
    const pages = previews.map((_, index) => source[index] ?? "");
    const { tools, tessdata } = this.configuration;
    const tesseract =
      tools.tesseract && pages.some((page) => !page.trim())
        ? await this.#program("tesseract")
        : undefined;
    if (tesseract) {
      await requireTessdata(tessdata, this.#roots);
      engines.push(await this.#version(tesseract));
    }
    for (const [index, preview] of previews.entries()) {
      if (pages[index]?.trim()) continue;
      const location = `page:${index + 1}`;
      if (!tesseract) {
        checks.push({
          code: "ocr_unavailable",
          severity: "warning",
          message:
            "No embedded text was observed on this page. OCR is not configured.",
          location,
        });
        continue;
      }
      const path = join(this.directory.input, preview.filename);
      await writeFile(path, preview.bytes, { flag: "wx", mode: 0o600 });
      try {
        const result = await this.#command(tesseract, [
          path,
          "stdout",
          "--tessdata-dir",
          tessdata,
          "-l",
          "eng",
          "-c",
          "preserve_interword_spaces=1",
        ]);
        const text = result.stdout.trim();
        pages[index] = text;
        checks.push(
          text
            ? {
                code: "ocr_text",
                severity: "info",
                message:
                  "OCR text requires verification against this page image.",
                location,
              }
            : {
                code: "ocr_empty",
                severity: "warning",
                message: "OCR found no readable text on this page.",
                location,
              },
        );
      } catch (cause) {
        if (!(cause instanceof Refusal) || cause.code !== "process_failed") {
          throw cause;
        }
        checks.push({
          code: "ocr_failed",
          severity: "error",
          message: cause.message,
          location,
        });
      }
    }
    const bytes = Buffer.from(`${pages.join("\f")}\f`);
    const truncated = bytes.length > LIMITS.renderTextBytes;
    const text = new TextDecoder().decode(
      bytes.subarray(0, LIMITS.renderTextBytes),
      { stream: truncated },
    );
    return { text, truncated };
  }

  async #extractText(
    pdftotext: Program,
    inputPDF: string,
    count: number,
    remainingBytes: number,
  ): Promise<{ text: string; truncated: boolean }> {
    const textPath = join(this.directory.output, "extracted.txt");
    const maximum = Math.min(LIMITS.fileBytes, remainingBytes);
    await this.#command(
      pdftotext,
      [
        "-f",
        "1",
        "-l",
        String(count),
        "-layout",
        "-enc",
        "UTF-8",
        inputPDF,
        textPath,
      ],
      maximum,
    );
    // Empty text is a valid observation for an image-only PDF.
    const bytes = await readOutput(textPath, maximum, "maybeEmpty");
    const truncated = bytes.byteLength > LIMITS.renderTextBytes;
    try {
      const text = new TextDecoder("utf-8", { fatal: true }).decode(
        bytes.subarray(0, LIMITS.renderTextBytes),
        { stream: truncated },
      );
      return { text, truncated };
    } catch {
      throw refusal(
        "engine_text_invalid",
        "The extracted text is not valid UTF-8.",
      );
    }
  }

  async #convert(office: Office, source: string, format: "pdf" | "xlsx") {
    const conversion = await office.prepareConversion(
      this.directory,
      source,
      format,
    );
    const output = await this.#command(office, conversion.arguments);
    office.verify(output.stdout);
    return conversion.outputPath;
  }
}
