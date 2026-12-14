# Project ownership

A Project can exist without a repository. Two Projects can use the same
directory without sharing instructions or private facts. Runtime owns the
Project's identity, name, instructions, archive state and revision because Run
admission needs them even when every optional provider is offline.

A Session owns its single optional Project membership. Joining requires an
existing Project. Moving or leaving requires an idle Session and its observed
revision. An imported Session starts unassigned.

## What a Run captures

Runtime captures the Project and workspace when a Segment opens. The Run's
checkpoint retains the initial instructions and their revision, so edits
apply to later Runs. Tool and context providers receive the captured Project
from Runtime. Model arguments cannot select it.

The workspace still determines filesystem access and folder approvals.
Repository discovery determines hook trust, Skills and agent documents.
[Memory](../../plugins/memory/README.md#scope-and-review) uses the directory
only for Sessions without a Project.

## What a Project view reads

Each provider stores the captured Project on its own objects. The Project
view combines those reads. A second membership table could diverge after a
provider commits a change. Knowledge base retrieval includes shared documents
and the current Project's documents. A Project archive of Deliverables shows
only that Project's work.

Archiving changes visibility in active lists and preserves membership and
data. `projects.list` includes both states unless the caller sets `archived`.
A pagination cursor belongs to the original filter.
