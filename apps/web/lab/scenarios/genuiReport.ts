const noteCheck = '?length($/draft/note, 6, _, "Enter a review note of at least six characters.")';
const thresholdCheck =
  '?numeric($/draft/threshold, 0.25, _, "Choose a confidence threshold of at least 0.25.")';
const sourceCheck =
  '?and([$/draft/reviewedSources, true], "Confirm that you reviewed the source documents before submitting this review.")';

export function review(validation = false, title = "Release 9007199254740993") {
  return `root = Column([title, note, threshold, ${validation ? "reviewedSources, " : ""}send, dialog, reset])
title = Text($/data/title)
$/data/title = ${JSON.stringify(title)}
$/draft/note = "original"
$/draft/portal = "${validation ? "Original source note" : ""}"
$/draft/threshold = 0.375
note = TextField("Review note", $/draft/note${validation ? ", " + noteCheck : ""})
threshold = Slider("Review confidence threshold", 0, 1, $/draft/threshold${validation ? ", " + thresholdCheck : ""})
${
  validation
    ? `$/draft/reviewedSources = true
reviewedSources = CheckBox("I checked the source documents", $/draft/reviewedSources, ${sourceCheck})`
    : ""
}
send = Button(caption, "primary", Event("followup", {message: "Review this", payload: {note: $/draft/note}})${validation ? `, [${noteCheck}, ${thresholdCheck}, ${sourceCheck}]` : ""})
caption = Text("Send review")
dialog = Dialog("Open captured dialog", portalNote)
portalNote = TextField("Portal note", $/draft/portal${validation ? ', _, "longText", ?length(6, _, "Enter at least six characters about the source review.")' : ""})
reset = Button(resetCaption, "borderless", Event("resetDraft"))
resetCaption = Text("Reset review")
`;
}

export const monthly = `root = Column([table, chart, source, parameter, submit])
$/data/excerpt = "January: 6,731 more records."
$/data/months = [{month: "2026-01", change: "6731"}, {month: "2026-02", change: "-4970"}]
$/draft/threshold = 12500
table = DataTable("Changes by month", [{field: "month", label: "Month", kind: "rowHeader"}, {field: "change", label: "Change (records)", kind: "quantity"}], $/data/months)
chart = BarChart("Monthly change (records)", "month", "change", $/data/months)
source = Evidence("January activity log", "Revision 1 · page 2 · line 4", $/data/excerpt)
parameter = Slider("Alert threshold (records)", 0, 20000, $/draft/threshold, 20000)
submit = Button(caption, _, Event("followup", {message: "Review this threshold", payload: {threshold: $/draft/threshold}}))
caption = Text("Review threshold")
`;

export const sources = `root = Column([table, chart])
$/data/sources = [
  {label: "Report A", state: "current", evidence: {excerpt: "420.00", revision: 1, page: 2}, measurement: {value: "420.00"}},
  {label: "Report B", state: "recheck", evidence: {excerpt: "310.00", revision: 1, page: 1}, measurement: {value: ""}},
  {label: "Monthly measurements from the northern observation network · 北部观测网络月度测量汇总", state: "current", evidence: {excerpt: "9007199254740993.00", revision: 2, page: 4}, measurement: {value: "9007199254740993.00"}}
]
table = DataTable("Reported measurements", [
  {field: "label", label: "Source", kind: "rowHeader"}, {field: "state", label: "Source state"},
  {field: "measurement/value", label: "Distance (m)", kind: "quantity"},
  {field: "evidence/excerpt", label: "Source text"}, {field: "evidence/revision", label: "Revision"}, {field: "evidence/page", label: "Page"}
], $/data/sources)
chart = BarChart("Measured distance (m)", "label", "measurement/value", $/data/sources)
`;

export const GENUI_REPORT = [
  "## Plugin delivery review",
  "The package contents and component activation were verified.",
  "```a2ui render",
  review(false, "Captured delivery review") + "```",
  "You can send a note above or reply in the chat.",
  "  ```a2ui render",
  '  root = Text("The review stays in this conversation.")',
  "  ```",
].join("\n");
