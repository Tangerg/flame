import { fromMarkdown } from "mdast-util-from-markdown";
import { unified } from "unified";
import { expect, it } from "vitest";
import { remarkSyntax } from "@/features/chat/message/ui/markdown/remarkSyntax";
import { DraftContent } from "@/features/composer/domain/draft";

const syntax = unified().use(remarkSyntax).freeze().data();

function messageParts(source: string) {
  const tree = fromMarkdown(source, {
    extensions: syntax.micromarkExtensions,
    mdastExtensions: syntax.fromMarkdownExtensions,
  });
  const paragraph = tree.children[0];
  if (paragraph?.type !== "paragraph") throw new Error("expected a message paragraph");
  return paragraph.children;
}

it("opens the full path in a quoted file reference from an existing message", () => {
  const path = "Delivery notes/Studio South/Weekly summary/README.md";
  const mention = `@"${path}"`;
  expect(messageParts(`Read ${mention} today.`)).toMatchObject([
    { type: "text", value: "Read " },
    {
      type: "link",
      data: { hProperties: { dataFileRef: path } },
      children: [{ type: "text", value: mention }],
    },
    { type: "text", value: " today." },
  ]);
});

it("preserves Markdown punctuation and escaped characters in a selected file name", () => {
  const path = String.raw`Studio "[North]"\_draft_/README.md`;
  const source = DraftContent.of([{ kind: "file", path }]).text;
  expect(messageParts(source)).toMatchObject([
    {
      type: "link",
      data: { hProperties: { dataFileRef: path } },
      children: [{ type: "text", value: source }],
    },
  ]);
});

it("links bare paths while leaving handles, code and Markdown link labels readable", () => {
  const [path, , code, , link, tail] = messageParts(
    '@README.md followed by `@"Code sample.md"` and [read @"A note.md" here](https://example.test) from @someone',
  );
  expect(path).toMatchObject({
    type: "link",
    data: { hProperties: { dataFileRef: "README.md" } },
  });
  expect(code).toMatchObject({ type: "inlineCode", value: '@"Code sample.md"' });
  expect(link).toMatchObject({ type: "link", url: "https://example.test" });
  if (link?.type !== "link") throw new Error("expected the authored Markdown link");
  expect(link.children.every(({ type }) => type === "text")).toBe(true);
  expect(tail).toMatchObject({ type: "text", value: " from @someone" });
});
