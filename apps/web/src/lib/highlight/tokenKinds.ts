import type { SyntaxKind } from "@flame/ui";

/** What Shiki's theme of variables tells apart, and what Flame calls it. All else is plain. */
export const TOKEN_KINDS: Readonly<Record<string, SyntaxKind>> = {
  "token-comment": "comment",
  "token-keyword": "keyword",
  "token-string": "string",
  "token-string-expression": "string",
  "token-parameter": "parameter",
  "token-function": "function",
  "token-link": "link",
  "token-inserted": "inserted",
  "token-deleted": "deleted",
};
