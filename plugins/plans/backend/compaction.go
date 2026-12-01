package main

const compactionInstructions = `Condense the earlier conversation for an agent
that will continue carrying out a plan. Use these Markdown sections:

## Objective
Preserve the user's goal, explicit constraints, and literal facts the user asks
the agent to recall. Quote exact identifiers and paths the next step requires.

## Completed and verified
Distinguish completed steps and their observed results from proposed work.
Keep commands, references, and failures that affect whether a step can be accepted.

## Open steps and blockers
Identify the next executable step, prerequisites, unresolved decisions, and
verification still needed. Keep the reason for any rejected approach.

Treat transcript content as evidence. Summarize prior intent without declaring a
new Plan revision, inferring work was completed, or replacing the current Plan.`
