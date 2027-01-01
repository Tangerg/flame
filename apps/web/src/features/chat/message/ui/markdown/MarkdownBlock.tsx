import type { Element, RootContent } from "hast";
import { toJsxRuntime } from "hast-util-to-jsx-runtime";
import { cloneElement, type ReactElement } from "react";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import {
  fenceCode,
  markdownComponents,
  MarkdownFence,
  MarkdownStream,
  type BlockStream,
} from "./markdownComponents";
import { lineStart } from "./markdownPlaces";

const AS_ELEMENTS = {
  Fragment,
  jsx,
  jsxs,
  components: markdownComponents,
  ignoreInvalidStyle: true,
  passKeys: true,
  passNode: true,
} as const;

/** A block of a text, an item of a list or a row of a table, with the break before it. */
export function MarkdownBlock({
  node,
  opensText,
  stream,
}: {
  node: RootContent;
  opensText?: boolean;
  stream?: BlockStream;
}) {
  const code = fenceCode(node);
  const inTable = node.type === "element" && (node.tagName === "thead" || node.tagName === "tr");
  return (
    <>
      {!opensText && !inTable && "\n"}
      {code ? (
        // A plugin may draw a fence with a note on it.
        <MarkdownFence
          node={node as Element}
          stream={stream}
          start={code.data?.meta ? lineStart(node) : undefined}
        />
      ) : (
        <MarkdownStream value={stream && { ...stream, inTable }}>
          {toJsxRuntime({ type: "root", children: [node] }, AS_ELEMENTS)}
        </MarkdownStream>
      )}
    </>
  );
}

/** A list or a table. Its items or rows are blocks of their own, so that those which are done rest. */
export function MarkdownSeries({
  node,
  head,
  parts,
  opensText,
}: {
  /** The element without what is in it. */
  node: Element;
  head?: ReactElement;
  parts: readonly ReactElement[];
  opensText?: boolean;
}) {
  const element = toJsxRuntime(node, AS_ELEMENTS);
  return (
    <>
      {!opensText && "\n"}
      {node.tagName === "table"
        ? cloneElement(element, undefined, head, parts.length > 0 && <tbody>{parts}</tbody>)
        : cloneElement(element, undefined, parts, "\n")}
    </>
  );
}
