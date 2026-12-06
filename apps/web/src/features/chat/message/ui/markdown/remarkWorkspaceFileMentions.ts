import type { Extension as FromMarkdownExtension } from "mdast-util-from-markdown";
import type { Code, Extension, State, Tokenizer } from "micromark-util-types";
import type { Processor } from "unified";
import { parseWorkspaceFileMention } from "@/features/agent/public/fileRefs";

declare module "micromark-util-types" {
  interface TokenTypeMap {
    workspaceFileMention: "workspaceFileMention";
  }
}

declare module "unified" {
  interface Data {
    micromarkExtensions?: Extension[];
    fromMarkdownExtensions?: FromMarkdownExtension[];
  }
}

const AT = 64;
const QUOTE = 34;
const BACKSLASH = 92;
const TOKEN = "workspaceFileMention";

// Micromark represents line endings, tabs and their padding as negative codes.
function atBoundary(code: Code): boolean {
  return code === null || code < 0 || /\s/u.test(String.fromCharCode(code));
}

const tokenize: Tokenizer = function (effects, ok, nok) {
  const context = this;

  return function start(code) {
    effects.enter(TOKEN);
    effects.consume(code);
    return afterAt;
  };

  function afterAt(code: Code): State | undefined {
    if (code !== QUOTE) return bare(code);
    effects.consume(code);
    return quoted;
  }

  function bare(code: Code): State | undefined {
    if (atBoundary(code)) return end(code);
    effects.consume(code);
    return bare;
  }

  function quoted(code: Code): State | undefined {
    if (code === null) return nok(code);
    effects.consume(code);
    if (code === QUOTE) return end;
    return code === BACKSLASH ? escaped : quoted;
  }

  function escaped(code: Code): State | undefined {
    if (code !== QUOTE && code !== BACKSLASH) return nok(code);
    effects.consume(code);
    return quoted;
  }

  function end(code: Code): State | undefined {
    const token = effects.exit(TOKEN);
    return parseWorkspaceFileMention(context.sliceSerialize(token)) === null ? nok(code) : ok(code);
  }
};

const syntax: Extension = { text: { [AT]: { tokenize, previous: atBoundary } } };

const fromMarkdown: FromMarkdownExtension = {
  enter: {
    workspaceFileMention(token) {
      const value = this.sliceSerialize(token);
      const path = parseWorkspaceFileMention(value);
      const insideLink = this.stack.some(
        ({ type }) =>
          type === "link" ||
          type === "linkReference" ||
          type === "image" ||
          type === "imageReference",
      );
      const label = { type: "text", value } as const;
      this.enter(
        path === null || insideLink
          ? label
          : {
              type: "link",
              url: "",
              data: { hProperties: { dataFileRef: path } },
              children: [label],
            },
        token,
      );
    },
  },
  exit: {
    workspaceFileMention(token) {
      this.exit(token);
    },
  },
};

export function remarkWorkspaceFileMentions(this: Processor): void {
  const data = this.data();
  (data.micromarkExtensions ??= []).push(syntax);
  (data.fromMarkdownExtensions ??= []).push(fromMarkdown);
}
