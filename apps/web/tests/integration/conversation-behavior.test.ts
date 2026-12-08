import { expect, it } from "vitest";
import { nextStreamOffset } from "@/features/chat/message/ui/markdown/streamReveal";
import { createAppearanceStore } from "@/features/theme/adapters/appearanceStore";
import { defaultAppearance } from "@/features/theme/kit/appearance";
import { APPEARANCE_STORAGE_KEY } from "@/features/theme/kit/documentTheme";

it("restores the old streaming preference alongside the saved activity preference", () => {
  const preferences = { ...defaultAppearance(), showActivitySteps: true };
  const { streamReveal, ...previous } = preferences;
  const values = new Map([
    [APPEARANCE_STORAGE_KEY, JSON.stringify({ state: previous, version: 0 })],
    ["flame.stream-reveal", JSON.stringify({ state: { streamReveal: "typewriter" }, version: 0 })],
  ]);
  const storage: Storage = {
    get length() {
      return values.size;
    },
    key: (index) => [...values.keys()][index] ?? null,
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => {
      values.set(key, value);
    },
    removeItem: (key) => {
      values.delete(key);
    },
    clear: () => values.clear(),
  };

  const settings = createAppearanceStore(() => storage);
  expect(settings.getState()).toMatchObject({
    showActivitySteps: true,
    streamReveal: "typewriter",
  });

  settings.getState().setStreamReveal(streamReveal);
  expect(createAppearanceStore(() => storage).getState()).toMatchObject({
    showActivitySteps: true,
    streamReveal: "smooth",
  });
});

it("advances Smooth by word and Typewriter by grapheme", () => {
  const text = "Hello world";
  expect(text.slice(0, nextStreamOffset(text, 0, "smooth"))).toBe("Hello");
  expect(text.slice(0, nextStreamOffset(text, 0, "typewriter"))).toBe("H");

  const glyphs = "👩🏽‍💻e\u0301!";
  const emojiEnd = nextStreamOffset(glyphs, 0, "typewriter");
  const accentEnd = nextStreamOffset(glyphs, emojiEnd, "typewriter");
  expect(glyphs.slice(0, emojiEnd)).toBe("👩🏽‍💻");
  expect(glyphs.slice(emojiEnd, accentEnd)).toBe("e\u0301");
});

it("keeps a bounded reveal delay when many characters arrive together", () => {
  const text = "A quick response can deliver an entire sentence in one chunk.";
  const next = nextStreamOffset(text, 0, "typewriter");
  expect(next).toBeGreaterThanOrEqual(text.length - 12);
  expect(next).toBeLessThan(text.length);
});
