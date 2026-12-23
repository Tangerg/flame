# Collect and validate input

Bind ChoicePicker to an array of stable strings even for a single choice.
Labels may be localized. Enable filtering for long lists. Use local ISO
date, time or combined values for DateTimeInput. Supply a label and enable
at least one of date and time. Supply both flags explicitly. Use calendar comparisons on dates only.
Reference the input IDs in a button check. `disabled` prevents editing and
`visible` controls presentation. Both can be dynamic booleans. Include only the intended values in the payload.

Use NumberField for a whole-number count such as seats or months. Supply a
number and static nonnegative integer bounds. Use Slider for exploring a
range and a number TextField bound to a string for exact decimal entry.
ChoicePicker with mutually exclusive chips provides a segmented choice.

```a2ui render
root = Column([regions, copies, reminders, deadline, send])
$/draft/regions = ["north"]
$/draft/copies = 1
$/draft/reminders = true
$/draft/date = "2026-08-14"
regions = ChoicePicker("Regions", "multipleSelection", [{label:"North", value:"north"}, {label:"South", value:"south"}], $/draft/regions, "chips", true)
copies = NumberField("Copies", $/draft/copies, 1, 10)
reminders = Switch("Send reminders", $/draft/reminders)
deadline = DateTimeInput($/draft/date, true, false, _, _, "Deadline", _, not($/draft/reminders))
send = Button(caption, "primary", Event("followup", {message:"Plan this review", payload:{regions:$/draft/regions, copies:$/draft/copies, reminders:$/draft/reminders, date:$/draft/date}}), ?areComponentsValid(["regions", "copies", "reminders", "deadline"], "Check review settings."))
caption = Text("Plan review")
```

For each field, append checks such as
`?length($/draft/note,6,_,"Enter at least six characters.")`. Check labels
and errors should explain how to finish the form. Guard submission with
`?areComponentsValid(["note"],"Check the note.")` using the component IDs
of all and only the inputs the action needs in its scope. Hidden fields still
count. Never use group checks recursively in a field's own checks.
