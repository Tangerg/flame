import type { Code, Construct, State } from "micromark-util-types";
import remarkMath from "remark-math";
import type { Processor } from "unified";

const DOLLAR = 36;
const BACKSLASH = 92;

// Micromark represents line endings, tabs and their padding as negative codes.
function isSpace(code: Code): boolean {
  return code === null || code < 0 || /\s/u.test(String.fromCharCode(code));
}

function isLineEnding(code: Code): boolean {
  return code === null || code < -2;
}

function isWord(code: Code): boolean {
  return code !== null && /\w/.test(String.fromCharCode(code));
}

/**
 * Prices and shell variables have a dollar sign too. A single one opens a formula only
 * right before it and apart from the word before, and closes it the other way round.
 */
const formula: Construct = {
  partial: true,
  tokenize(effects, ok, nok) {
    const afterWord = isWord(this.previous);
    let last: Code = null;

    return function open(code) {
      effects.enter("data");
      effects.consume(code);
      return first;
    };

    function first(code: Code): State | undefined {
      if (code === DOLLAR) return done(code);
      return afterWord || isSpace(code) ? nok(code) : inside(code);
    }

    function inside(code: Code): State | undefined {
      if (isLineEnding(code)) return nok(code);
      if (code === DOLLAR) {
        if (isSpace(last) || last === BACKSLASH) return nok(code);
        effects.consume(code);
        return after;
      }
      last = code;
      effects.consume(code);
      return inside;
    }

    function after(code: Code): State | undefined {
      return isWord(code) || code === DOLLAR ? nok(code) : done(code);
    }

    function done(code: Code): State | undefined {
      effects.exit("data");
      return ok(code);
    }
  },
};

export function remarkFormulas(this: Processor) {
  remarkMath.call(this);
  const { text } = this.data().micromarkExtensions!.at(-1)!;
  const math = text![DOLLAR] as Construct;
  text![DOLLAR] = {
    ...math,
    tokenize(effects, ok, nok) {
      return effects.check(formula, math.tokenize.call(this, effects, ok, nok), nok);
    },
  };
}
