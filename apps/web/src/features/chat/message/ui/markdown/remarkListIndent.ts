import type { ListItem, Root, RootContent } from "mdast";
import type { VFile } from "vfile";
import { isBlankBetween } from "./markdownPlaces";

/**
 * A model sets what belongs to a numbered item three spaces in, however long the number is. From
 * the tenth item on that is one too few: the parser begins a block of its own there, and the next
 * number begins another list.
 */
export function remarkListIndent() {
  return (tree: Root, file: VFile) => {
    const source = String(file);
    const blocks: RootContent[] = [];
    for (const block of tree.children) {
      const list = blocks.at(-1);
      if (list?.type !== "list" || !list.ordered || !list.position || !block.position) {
        blocks.push(block);
        continue;
      }
      const item = list.children.at(-1)!;
      if (block.position.start.column > item.position!.start.column) {
        item.spread = item.spread || isBlankBetween(item, block);
        item.children.push(block as ListItem["children"][number]);
        item.position!.end = block.position.end;
      } else if (
        block.type === "list" &&
        source.startsWith(nextMark(item, source), block.position.start.offset)
      ) {
        list.spread = list.spread || block.spread || isBlankBetween(list, block);
        list.children.push(...block.children);
      } else {
        blocks.push(block);
        continue;
      }
      list.position.end = block.position.end;
    }
    tree.children = blocks;
  };
}

/** What the item behind a numbered one begins with. */
function nextMark({ position }: ListItem, source: string) {
  const [, number, mark] = /^(\d+)(.)/.exec(source.slice(position!.start.offset))!;
  return `${Number(number) + 1}${mark}`;
}
