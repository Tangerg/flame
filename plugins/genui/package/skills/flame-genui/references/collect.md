# Collect and validate input

Use only the fields and constraints the user requested. For a message,
label the button as sending a message. Never imply that a follow-up will
run an installed command. Use the actions page for a real operation.

```a2ui render
root = Column([note, send])
$/draft/note = ""
note = TextField("Feedback", $/draft/note, ?length($/draft/note,8,_,"Enter at least eight characters."))
send = Button(caption, "primary", Event("followup", {message:"Discuss my feedback",payload:{note:$/draft/note}}), ?areComponentsValid(["note"],"Check your feedback."))
caption = Text("Send feedback")
```

Append checks only for requested constraints. For a required value use
`?required($/draft/name,"Enter a name.")`. Reserve `length` for explicit
text-length limits and use `_` for an omitted bound.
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

• DateTimeInput(value, enableDate (static), enableTime (static), min?, max?, label?, weight? (static), disabled?, visible?, checks? (static))
• dateEquals(a, b)
• dateIsBefore(a, b)
• dateIsBeforeOrEqual(a, b)
• addDays(date, days)
• daysBetween(a, b)
• formatDate(value, format)
• ChoicePicker(label?, variant? (static), options (static), value, displayStyle? (static), filterable? (static), weight? (static), disabled?, visible?, checks? (static))  variant="multipleSelection"|"mutuallyExclusive"  displayStyle="checkbox"|"chips"
• CheckBox(label, value, weight? (static), disabled?, visible?, checks? (static))
• Switch(label, value, weight? (static), disabled?, visible?, checks? (static))
• email(value)
• regex(value, pattern)
• length(value, min?, max?)
• numeric(value, min?, max?)
• and(values)
• or(values)
• not(value)
• contains(items, value)
• areComponentsValid(componentIds)
• formatString(value)
