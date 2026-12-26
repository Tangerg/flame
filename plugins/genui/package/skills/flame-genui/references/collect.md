# Collect and validate input

Use persistent labels with units. Group related short fields together.
Explain how to fix a failed check at the field. Name the effect of a
submit button. A local preview needs no submit.

Use only the fields and constraints the user requested. For a message,
label the button as sending a message. A local form needs no button. Never imply that a follow-up will
run an installed command. Use the actions page for a real operation.

```a2ui render
root = Column([note, send])
$/draft/note = ""
note = TextField("Feedback", $/draft/note, ?required($/draft/note,"Enter feedback."))
send = Button(caption, "primary", Event("followup", {message:"Discuss my feedback",payload:{note:$/draft/note}}), ?areComponentsValid(["note"],"Check your feedback."))
caption = Text("Send feedback")
```

Append checks only for requested constraints. Use `?length($/draft/note,8,_,"Enter at least eight characters.")`
only for an explicit length limit. Use `_` for an omitted bound.
A button checks all and only the inputs it needs, by ID in the same scope.
Hidden fields still count. Never use group checks inside a field.

ChoicePicker binds an array of stable strings even for one selected option.
Use `required` to check for a nonempty selection. For a segmented choice
use "mutuallyExclusive" with "chips".
For long lists use "multipleSelection" or "mutuallyExclusive" with
`filterable=true`. NumberField accepts nonnegative whole counts. For decimal
entry use TextField with `variant="number"` and a string. For DateTimeInput
pass both date and time flags with at least one true. Use local ISO values.

```a2ui render
root = Column([mode, deadline, reminder])
$/draft/mode = ["video"]
$/draft/remind = true
$/draft/date = "2027-03-02"
mode = ChoicePicker("Format", "mutuallyExclusive", [{label:"Video",value:"video"},{label:"In person",value:"room"}], $/draft/mode, displayStyle="chips", ?required($/draft/mode,"Choose a format."))
deadline = DateTimeInput($/draft/date, true, false, label="Date")
reminder = Switch("Include reminder", $/draft/remind)
```

## Additional signatures

• DateTimeInput(value, enableDate*, enableTime*, min?, max?, label?, weight?*, disabled?, visible?, checks?*)
• dateEquals(a, b)
• dateIsBefore(a, b)
• dateIsBeforeOrEqual(a, b)
• addDays(date, days)
• daysBetween(a, b)
• formatDate(value, format)
• ChoicePicker(label?, variant?*, options*, value, displayStyle?*, filterable?*, weight?*, disabled?, visible?, checks?*)  variant="multipleSelection"|"mutuallyExclusive"  displayStyle="checkbox"|"chips"
• CheckBox(label, value, weight?*, disabled?, visible?, checks?*)
• Switch(label, value, weight?*, disabled?, visible?, checks?*)
• email(value)
• regex(value, pattern)
• length(value, min?, max?)
• numeric(value, min?, max?)
• and(values)
• or(values)
• not(value)
• contains(items, value)
• areComponentsValid(componentIds)
