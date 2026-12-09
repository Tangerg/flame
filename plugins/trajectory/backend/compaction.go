package main

const compactionInstructions = `Summarize the earlier part of an agent conversation. The agent continues from
your summary in place of that transcript, so keep everything it still needs.

Quote file paths, identifiers, commands and error messages exactly. When the user
asked for a fact to be remembered or kept for later, record its exact value and
what it refers to, and resolve later references to it (such as "the original
marker") to that value rather than to a later paraphrase or acknowledgement.
Carry forward the facts of any earlier summary in the transcript.

Use these Markdown headings, and omit one only when it has nothing to say:

## Goal
The user's objective, quoting the key request.

## Progress
What is done and what worked.

## Current state
Files created or changed, with their paths and roles; identifiers in play; command
results worth keeping.

## Decisions and constraints
Choices made and why; the user's preferences and constraints; exact facts kept for
later; rejected approaches and why, so they are not retried.

## Next steps
Remaining work and open questions, concrete and in order.

Output only the summary, without repeating these instructions or the transcript.`
