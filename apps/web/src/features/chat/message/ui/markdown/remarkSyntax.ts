import type { PluggableList } from "unified";
import remarkBreaks from "remark-breaks";
import remarkCjkFriendly from "remark-cjk-friendly";
import remarkGfm from "remark-gfm";
import { remarkAddresses } from "./remarkAddresses";
import { remarkFormulas } from "./remarkFormulas";
import { remarkWorkspaceFileMentions } from "./remarkWorkspaceFileMentions";

export const remarkSyntax: PluggableList = [
  remarkWorkspaceFileMentions,
  // In Chinese a single tilde stands between two numbers.
  [remarkGfm, { singleTilde: false }],
  remarkAddresses,
  remarkBreaks,
  remarkCjkFriendly,
  remarkFormulas,
];
