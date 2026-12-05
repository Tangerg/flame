import { expect, it } from "vitest";
import { ComposerDraft } from "@/features/composer/domain/composerDraft";
import { DraftContent } from "@/features/composer/domain/draft";

it("begins a file reference from an empty draft without replacing existing input", () => {
  const empty = ComposerDraft.empty();
  const prefix = "Verify the claims using";
  expect(empty.startFileReference(prefix).value).toBe(`${prefix} @`);

  const written = empty.withContent(DraftContent.fromText("Keep this draft"));
  expect(written.startFileReference(prefix)).toBe(written);
  expect(written.startFileReference().value).toBe("Keep this draft @");

  const attachment = empty.addReference({ id: "ref", label: "Source", text: "Keep this excerpt" });
  expect(attachment.startFileReference(prefix)).toBe(attachment);
});
