# Forms

Bind ChoicePicker to an array of stable strings even for a single choice.
Labels may be localized. Enable filtering for long lists. Use local ISO
date, time or combined values for DateTimeInput. Supply a label and enable
at least one of date and time. Supply both flags explicitly. Use calendar comparisons on dates only.
Reference the input IDs in a button check. `disabled` prevents editing and
`visible` controls presentation. Both can be dynamic booleans. See
`references/calculations.md` for conditional expressions.

```a2ui render
root = Column([regions, reminders, deadline, send])
$/draft/regions = ["north"]
$/draft/reminders = true
$/draft/date = "2026-08-14"
regions = ChoicePicker("Regions", "multipleSelection", [{label:"North", value:"north"}, {label:"South", value:"south"}], $/draft/regions, "chips", true)
reminders = Switch("Send reminders", $/draft/reminders)
deadline = DateTimeInput($/draft/date, true, false, _, _, "Deadline", _, not($/draft/reminders))
send = Button(caption, "primary", Event("followup", {message:"Plan this review", payload:{regions:$/draft/regions, reminders:$/draft/reminders, date:$/draft/date}}), ?areComponentsValid(["regions", "reminders", "deadline"], "Check review settings."))
caption = Text("Plan review")
```
