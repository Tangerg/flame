# AGENTS.md documents

This plugin gives the model the instructions that people write down in
`AGENTS.md` files. It looks at the files before every message that starts a Run,
so an edit counts from the next message on. Turn the plugin off to work without
them.

## Which documents apply

The model reads them in this order, the most general first:

1. `.flame/AGENTS.md` and `.agents/AGENTS.md` in the home directory.
2. `.flame/AGENTS.md` and `AGENTS.md` in every directory from the root of the
   repository down to the working directory of the Run. Outside of a repository,
   only the working directory counts.

Except in `.flame`, `agents.md` counts where there is no `AGENTS.md`. A file that
several of these paths lead to is read once.

## When a document stops a message

No Run starts without a document that applies to it. The message is refused, and
the user reads which file is the reason, when

- the documents have more than 32 KiB together, because every model call repeats
  them;
- a link leads out of the repository, or out of the home directory for the
  documents there. A cloned repository could otherwise send any file of the user
  to the model provider;
- a document cannot be read or is not UTF-8 text.

`/agent-docs` in the CLI lists the documents of the current workspace with their
sizes and the limit, also when they are too long.
