import { expect, it } from "vitest";
import { nextStreamOffset } from "@/features/chat/message/ui/markdown/streamReveal";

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
