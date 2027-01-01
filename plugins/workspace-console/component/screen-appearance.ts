import type { ITerminalOptions, ITheme } from "@xterm/xterm";
import { color, room, surface } from "@flame/ui/tokens.stylex";
import type { Size } from "./channel";

/** As light and as strong as the ink of success, and so as easy to read. */
const hue = (degrees: number) =>
  `oklch(from ${color.successSoftForeground} l c ${degrees})`;
const bright = (ink: string) =>
  `color-mix(in oklab, ${ink} 70%, ${color.foreground})`;

const inks = {
  red: color.dangerSoftForeground,
  green: color.successSoftForeground,
  yellow: color.warningSoftForeground,
  blue: hue(255),
  magenta: hue(325),
  cyan: hue(210),
};

const colors = {
  ...inks,
  foreground: color.foreground,
  cursor: color.foreground,
  cursorAccent: room.ground,
  black: `light-dark(${color.foreground}, #000)`,
  white: `light-dark(${color.muted}, ${color.foregroundSoft})`,
  brightBlack: color.foregroundFaint,
  brightRed: bright(inks.red),
  brightGreen: bright(inks.green),
  brightYellow: bright(inks.yellow),
  brightBlue: bright(inks.blue),
  brightMagenta: bright(inks.magenta),
  brightCyan: bright(inks.cyan),
  brightWhite: color.foreground,
  selectionBackground: `color-mix(in oklab, ${color.accent} 30%, transparent)`,
  scrollbarSliderBackground: surface.scrollThumb,
  scrollbarSliderHoverBackground: `color-mix(in oklch, ${color.foreground} 25%, transparent)`,
  scrollbarSliderActiveBackground: `color-mix(in oklch, ${color.foreground} 35%, transparent)`,
};

/** The colors of found text, which the search takes without transparency. */
const marks = {
  found: `color-mix(in oklab, ${color.accent} 32%, ${room.ground})`,
  current: color.accent,
};

/** Programs draw with symbols that the usual fonts do not have. */
const SYMBOL_FONTS = [
  "Symbols Nerd Font Mono",
  "JetBrainsMono Nerd Font Mono",
  "MesloLGS NF",
  "Hack Nerd Font Mono",
  "FiraCode Nerd Font Mono",
];

/** What a browser draws for the colors of an element, as xterm reads them. */
function drawn<Name extends string>(
  element: HTMLElement,
  values: Record<Name, string>,
): Record<Name, string> {
  const { ownerDocument: page } = element;
  const probe = page.createElement("i");
  probe.hidden = true;
  element.append(probe);
  const pixel = new OffscreenCanvas(1, 1).getContext("2d", {
    willReadFrequently: true,
  })!;
  const names = Object.keys(values) as Name[];
  const read = names.map((name) => {
    probe.style.color = values[name];
    pixel.clearRect(0, 0, 1, 1);
    pixel.fillStyle = getComputedStyle(probe).color;
    pixel.fillRect(0, 0, 1, 1);
    const parts = [...pixel.getImageData(0, 0, 1, 1).data];
    if (parts[3] === 255) parts.pop();
    return [
      name,
      "#" + parts.map((part) => part.toString(16).padStart(2, "0")).join(""),
    ];
  });
  probe.remove();
  return Object.fromEntries(read);
}

export function readFont(element: HTMLElement) {
  const style = getComputedStyle(element);
  const symbols = SYMBOL_FONTS.map((name) => JSON.stringify(name)).join();
  return {
    fontFamily: style.fontFamily + "," + symbols,
    fontSize: parseFloat(style.fontSize),
  };
}

/**
 * The room of one letter. xterm tells it only rounded, and so a little
 * different for each number of columns.
 */
export function cellSize({ fontFamily, fontSize }: ITerminalOptions): Size {
  const context = new OffscreenCanvas(1, 1).getContext("2d")!;
  context.font = fontSize + "px " + fontFamily;
  const letter = context.measureText("W");
  const height = letter.fontBoundingBoxAscent + letter.fontBoundingBoxDescent;
  return {
    width: letter.width,
    height: Math.ceil(height * devicePixelRatio) / devicePixelRatio,
  };
}

export function readColors(element: HTMLElement) {
  const { ground, found, current, ...theme } = drawn(element, {
    ...colors,
    ...marks,
    ground: room.ground,
  });
  return {
    theme: {
      ...theme,
      // The ground of the view shows through, with the texture it may have.
      background: ground + "00",
      overviewRulerBorder: "#00000000",
    } satisfies ITheme,
    found,
    current,
  };
}
