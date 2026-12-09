package main

const compactionInstructions = `Summarize the earlier part of an agent conversation for an agent that continues
carrying out a plan. Quote paths, identifiers and commands exactly, keep the exact
facts the user asked to be remembered, and carry forward the facts of any earlier
summary in the transcript.

Use these Markdown headings:

## Objective
The user's goal and explicit constraints.

## Completed and verified
Steps that are done, with their observed results. Keep the commands, references
and failures that decide whether a step is accepted. Do not count proposed work
as done.

## Open steps and blockers
The next step to take, its prerequisites, unresolved decisions and the
verification still needed. Keep the reason any approach was rejected.

The transcript is evidence of what happened. Summarize it without declaring a new
plan version, assuming unverified work is done, or replacing the current plan.
Output only the summary.`
