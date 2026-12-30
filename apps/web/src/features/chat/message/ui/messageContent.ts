export const MESSAGE_CONTENT_CLASS = "msg-content";

export const MESSAGE_CONTENT_SELECTOR = `.${MESSAGE_CONTENT_CLASS}`;

/** Marks a Markdown text, in a message or on its own. */
export const MARKDOWN_ROOT = { "data-markdown": "" } as const;

export const MARKDOWN_SELECTOR = "[data-markdown]";
