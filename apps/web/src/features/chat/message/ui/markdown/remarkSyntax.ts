import type { PluggableList } from "unified";
import remarkBreaks from "remark-breaks";
import remarkCjkFriendly from "remark-cjk-friendly";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import { remarkWorkspaceFileMentions } from "./remarkWorkspaceFileMentions";

export const remarkSyntax: PluggableList = [
  remarkWorkspaceFileMentions,
  remarkGfm,
  remarkBreaks,
  remarkCjkFriendly,
  [remarkMath, { singleDollarTextMath: false }],
];
