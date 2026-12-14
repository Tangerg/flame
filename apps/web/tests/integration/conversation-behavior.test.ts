import { expect, it } from "vitest";
import { FADE_MS, StreamPacer, type StreamUnit } from "@/ui/atoms/stream-reveal";

function changes(text: string, unit: StreamUnit) {
  const pacer = new StreamPacer("", true);
  pacer.receive(text, true, 0);
  const seen = new Set<string>();
  for (let now = 8; now <= 500; now += 8) {
    pacer.advance(now, 8, unit, FADE_MS);
    if (pacer.view.text) seen.add(pacer.view.text);
  }
  return [...seen];
}

it("shows complete words in Smooth, individual CJK characters and intact graphemes in Typewriter", () => {
  expect(changes("Hello world", "word")[0]).toBe("Hello");
  expect(changes("Hello world", "letter")[0]).toBe("H");
  expect(changes("👩🏽‍💻e\u0301!", "letter")).toEqual(["👩🏽‍💻", "👩🏽‍💻e\u0301", "👩🏽‍💻e\u0301!"]);
  expect(changes("你好，世界！", "word")).toEqual(["你", "你好，", "你好，世", "你好，世界！"]);
});

it("paces a burst across frames and finishes within 300ms of the last update", () => {
  const text = "A quick response can deliver an entire sentence in one chunk.".repeat(8);
  const pacer = new StreamPacer("", true);
  pacer.receive(text, true, 0);
  pacer.advance(16, 16, "word", FADE_MS);
  expect(pacer.view.text.length).toBeLessThan(text.length / 2);
  for (let now = 32; now <= 160; now += 16) pacer.advance(now, 16, "word", FADE_MS);
  expect(pacer.view.text.length).toBeGreaterThan(0);
  expect(pacer.view.text.length).toBeLessThan(text.length);
  pacer.receive(text, false, 160);
  for (let now = 176; now <= 460; now += 16) pacer.advance(now, 16, "word", FADE_MS);
  expect(pacer.view.text).toBe(text);
});

it("keeps split words and CJK punctuation together across pauses", () => {
  const pacer = new StreamPacer("", true);
  pacer.receive("你好", true, 0);
  pacer.advance(80, 80, "word", FADE_MS);
  expect(pacer.view.text).toBe("你");
  pacer.receive("你好，wel", true, 220);
  pacer.advance(300, 80, "word", FADE_MS);
  expect(pacer.view.text).toBe("你好，");
  pacer.receive("你好，welcome!", false, 400);
  pacer.advance(690, 16, "word", FADE_MS);
  expect(pacer.view.text).toBe("你好，welcome!");
});

it("shows the current snapshot immediately on replacement or when motion is turned off", () => {
  const pacer = new StreamPacer("Earlier text. ", true);
  pacer.receive("Earlier text. A burst of new text.", true, 0);
  pacer.advance(16, 16, "letter", FADE_MS);
  expect(pacer.view.text).toBe("Earlier text. A");
  pacer.receive("Revised answer.", true, 32);
  expect(pacer.view.text).toBe("Revised answer.");
  pacer.receive("Revised answer. All visible.", true, 48, false);
  expect(pacer.view.text).toBe("Revised answer. All visible.");
  expect(pacer.advance(64, 16, "letter", FADE_MS)).toBe(false);
});
