---
name: review-research-evidence
description: Verify a Project question against original sources and reuse a reviewed research method.
---

Establish the question, relevant definitions and dates, permitted sources,
deadline, and what evidence would resolve it. If the user selects reviewed work,
call `knowledgebase_read_research` with its ID and revision in the current Project
Session. Use the returned method version and inspect the retained claims before
reusing it. For work needing recheck, revisit the affected evidence. Stop relying
on a claim whose source is unavailable.

Use `knowledgebase_read_document` with the material ID and revision to get the page
count and any PDF extraction gaps. Request a page or an exact line range to
inspect the source. Search results give the starting page, line and column of
each excerpt. Record the portions actually inspected and any unreadable or
unexamined portions. For a fixed-layout table, use `knowledgebase_read_table` to
locate the actual cells before citing them. For each proposed claim, include the strongest
supporting and conflicting passages with their revision and selection. Check
whether apparently independent sources have a common origin. Check whether a
difference comes from dates, definitions, units or a genuine contradiction.
Keep conflicts and missing coverage visible. Record unresolved questions with
the evidence still needed.

Ask the user to review and accept conclusions in Project research. Record the
reusable method there with its scope, source rules, deadline and acceptance
criteria. When updating a report, use the original Deliverables revision and
attach the revised evidence to the same reviewed work. Read the original
method and claim revisions again when a later Session resumes this work.
