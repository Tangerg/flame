import type { Code, Construct, State, Token } from "micromark-util-types";
import remarkMath from "remark-math";
import type { Processor } from "unified";

declare module "micromark-util-types" {
  interface TokenTypeMap {
    mathFlow: "mathFlow";
    mathFlowFence: "mathFlowFence";
    mathFlowValue: "mathFlowValue";
    mathText: "mathText";
    mathTextData: "mathTextData";
    mathTextSequence: "mathTextSequence";
  }
}

/** What tells the code of a formula from other code. */
export const FORMULA_CLASS = "language-math";

const DOLLAR = 36;
const BACKSLASH = 92;

/** What a formula consists of, and the second sign of its last mark by its first mark. */
const IN_LINE = {
  formula: "mathText",
  mark: "mathTextSequence",
  body: "mathTextData",
  ends: new Map([
    ["\\(", ")"],
    ["\\[", "]"],
  ]),
} as const;
const ON_LINES = {
  formula: "mathFlow",
  mark: "mathFlowFence",
  body: "mathFlowValue",
  ends: new Map([
    ["$$", "$"],
    ["\\[", "]"],
  ]),
} as const;

// Micromark represents line endings, tabs and their padding as negative codes.
function signOf(code: Code): string {
  return code === null || code < 0 ? " " : String.fromCharCode(code);
}

function isLineEnding(code: Code): boolean {
  return code === null || code < -2;
}

/**
 * Prices and shell variables have a dollar sign too. A single one opens a formula only
 * right before it and apart from the word before, and closes it the other way round.
 */
const dollars: Construct = {
  partial: true,
  tokenize(effects, ok, nok) {
    const afterWord = /\w/.test(signOf(this.previous));
    let last: Code = null;

    return function open(code) {
      effects.enter("data");
      effects.consume(code);
      return first;
    };

    function first(code: Code): State | undefined {
      if (code === DOLLAR) return done(code);
      return afterWord || /\s/u.test(signOf(code)) ? nok(code) : inside(code);
    }

    function inside(code: Code): State | undefined {
      if (isLineEnding(code)) return nok(code);
      if (code === DOLLAR) {
        if (/[\s\\]/u.test(signOf(last))) return nok(code);
        effects.consume(code);
        return after;
      }
      last = code;
      effects.consume(code);
      return inside;
    }

    function after(code: Code): State | undefined {
      return /[\w$]/.test(signOf(code)) ? nok(code) : done(code);
    }

    function done(code: Code): State | undefined {
      effects.exit("data");
      return ok(code);
    }
  },
};

/**
 * Reads a formula between two marks of two signs, in a line or on lines of its own. As in TeX
 * there is no blank line in it, so a mark without its second one cannot take the rest of a text.
 */
function marked({ formula, mark, body, ends }: typeof IN_LINE | typeof ON_LINES): Construct {
  const isBlock = formula === ON_LINES.formula;
  return {
    name: formula,
    concrete: isBlock,
    tokenize(effects, ok, nok) {
      const context = this;
      let first = "";
      let end: string | undefined;
      let token: Token;
      let isFormula = false;
      let isBlank = false;

      return function begin(code) {
        first = signOf(code);
        effects.enter(formula);
        effects.enter(mark);
        effects.consume(code);
        return open;
      };

      function open(code: Code): State | undefined {
        end = ends.get(first + signOf(code));
        if (!end) return nok(code);
        effects.consume(code);
        effects.exit(mark);
        return between;
      }

      function between(code: Code): State | undefined {
        if (code === null) return nok(code);
        if (isLineEnding(code)) {
          if (isBlank) return nok(code);
          isBlank = true;
          effects.enter("lineEnding");
          effects.consume(code);
          effects.exit("lineEnding");
          return nextLine;
        }
        if (signOf(code) === first) {
          token = effects.enter(mark);
          effects.consume(code);
          return second;
        }
        effects.enter(body);
        return inside(code);
      }

      function nextLine(code: Code): State | undefined {
        return isBlock && context.parser.lazy[context.now().line] ? nok(code) : between(code);
      }

      function inside(code: Code): State | undefined {
        const sign = signOf(code);
        if (isLineEnding(code) || sign === first) {
          effects.exit(body);
          return between(code);
        }
        if (sign.trim()) {
          isBlank = false;
          // Brackets in a line may only be kept from being read as a link.
          isFormula ||= isBlock || end !== "]" || /[\^_=+*/<>-]/.test(sign);
        }
        effects.consume(code);
        return inside;
      }

      function second(code: Code): State | undefined {
        if (signOf(code) === end) {
          if (!isFormula) return nok(code);
          effects.consume(code);
          effects.exit(mark);
          effects.exit(formula);
          return isBlock ? rest : ok;
        }
        // A backslash belongs to what stands behind it, which may be another one.
        token.type = body;
        isFormula = true;
        isBlank = false;
        if (isLineEnding(code)) return inside(code);
        effects.consume(code);
        return inside;
      }

      function rest(code: Code): State | undefined {
        if (isLineEnding(code)) return ok(code);
        if (signOf(code).trim()) return nok(code);
        effects.enter("whitespace");
        effects.consume(code);
        effects.exit("whitespace");
        return rest;
      }
    },
  };
}

/** Formulas between dollar signs, and between the marks of LaTeX that many models write. */
export function remarkFormulas(this: Processor) {
  remarkMath.call(this);
  const syntax = this.data().micromarkExtensions!.at(-1)!;
  const math = syntax.text![DOLLAR] as Construct;
  const block = marked(ON_LINES);
  syntax.flow = { [DOLLAR]: block, [BACKSLASH]: block };
  syntax.text = {
    [DOLLAR]: {
      ...math,
      tokenize(effects, ok, nok) {
        return effects.check(dollars, math.tokenize.call(this, effects, ok, nok), nok);
      },
    },
    [BACKSLASH]: marked(IN_LINE),
  };
}
