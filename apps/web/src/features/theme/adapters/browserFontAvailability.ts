import { type FontAvailability } from "@/features/theme/application/preferences/systemFonts";

export function createBrowserFontAvailability(document: Document): FontAvailability {
  const measured = new Map<string, number>();
  let context: CanvasRenderingContext2D | null = null;

  function textWidth(stack: string, text: string): number {
    const key = `${stack}\0${text}`;
    const remembered = measured.get(key);
    if (remembered !== undefined) return remembered;
    context ??= document.createElement("canvas").getContext("2d");
    if (!context) throw new Error("font measurement requires a 2D canvas context");
    context.font = `48px ${stack}`;
    const width = context.measureText(text).width;
    measured.set(key, width);
    return width;
  }

  const SHAPE = "mmmiiiWWW@#%";

  function isAvailable(family: string): boolean {
    return (
      textWidth(`"${family}", serif`, SHAPE) !== textWidth("serif", SHAPE) ||
      textWidth(`"${family}", monospace`, SHAPE) !== textWidth("monospace", SHAPE)
    );
  }

  function hasTabularFigures(family: string): boolean {
    const stack = `"${family}", monospace`;
    return textWidth(stack, "0000000000") === textWidth(stack, "1111111111");
  }

  return { isAvailable, hasTabularFigures };
}
