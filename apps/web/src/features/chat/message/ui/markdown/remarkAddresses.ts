import type { Code, Construct, State, TokenType } from "micromark-util-types";
import type { Processor } from "unified";

declare module "micromark-util-types" {
  interface TokenTypeMap {
    literalAutolink: "literalAutolink";
    literalAutolinkHttp: "literalAutolinkHttp";
    literalAutolinkWww: "literalAutolinkWww";
  }
}

const TOKENS = new Map<string | undefined, TokenType>([
  ["protocolAutolink", "literalAutolinkHttp"],
  ["wwwAutolink", "literalAutolinkWww"],
]);

/** Signs at the end of an address belong to the text around it. */
const SIGN = /[!"'()*,.:;?\]_~]/;
const FOREIGN_SIGN = /(?![!-~])[\p{P}\p{S}]/u;
const WIDE = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u;

const letterOf = (code: Code) => (code === null || code <= 32 ? " " : String.fromCharCode(code));
const isForeign = (code: Code) => code !== null && code > 127;

/**
 * Chinese, Japanese and Korean go on right behind an address. Their signs end it, and so do their
 * letters unless they begin a part of it.
 */
function goesOn(address: string, letter: string): boolean {
  if (/[\s<]/.test(letter) || FOREIGN_SIGN.test(letter)) return false;
  return !WIDE.test(letter) || WIDE.test(address) || /[/=#]$/.test(address);
}

function bounded(construct: Construct): Construct {
  const token = TOKENS.get(construct.name);
  if (!token) return construct;
  return {
    name: construct.name,
    previous(code) {
      return isForeign(code) || construct.previous!.call(this, code);
    },
    tokenize(effects, ok, nok) {
      const previous = isForeign(this.previous) ? null : this.previous;
      let address = "";
      let open = 0;

      const begins: Construct = {
        partial: true,
        tokenize: (...then) => construct.tokenize.call({ ...this, previous }, ...then),
      };
      /** One more letter, and the signs before it. */
      const part: Construct = {
        partial: true,
        tokenize: (_, taken, left) => {
          const read: State = (code) => {
            const letter = letterOf(code);
            if (!goesOn(address, letter)) return left(code);
            effects.consume(code);
            address += letter;
            if (letter === "(") open++;
            if (letter === ")" && open) {
              open--;
              return taken;
            }
            return SIGN.test(letter) ? read : taken;
          };
          return read;
        },
      };

      const more: State = (code) => effects.attempt(part, more, end)(code);
      const end: State = (code) => {
        effects.exit(token);
        effects.exit("literalAutolink");
        return ok(code);
      };
      return effects.check(
        begins,
        (code) => {
          effects.enter("literalAutolink");
          effects.enter(token);
          return more(code);
        },
        nok,
      );
    },
  };
}

/** Ends an address where the writing around it goes on. Stands behind `remarkGfm`. */
export function remarkAddresses(this: Processor) {
  const { text } = this.data().micromarkExtensions!.at(-1)!;
  for (const letter of "HhWw") {
    const code = letter.charCodeAt(0);
    text![code] = (text![code] as Construct[]).map(bounded);
  }
}
