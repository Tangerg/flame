# Collect and validate input

Use persistent labels with units. Group related short fields together.
Explain how to fix a failed check at the field. Name the effect of a
submit button. A local preview needs no submit.

Put each check on its field once. The button's `?areComponentsValid`
automatically disables submission until those fields are valid. Omit
`disabled`. Use `?length` only for explicit length limits. It checks a
bound and returns a validation result. Never use it to count characters.
Use `_` for an omitted bound.

```a2ui render
root = Column([note, send])
$/draft/note = ""
note = TextField("Feedback", $/draft/note, ?length($/draft/note,8,_,"Enter at least eight characters."))
send = Button(caption, "primary", Event("followup", {message:"Discuss my feedback",payload:{note:$/draft/note}}), ?areComponentsValid(["note"],"Check your feedback."))
caption = Text("Send feedback")
```

A button checks all and only the inputs it needs, by ID in the same scope.
Hidden fields still count. Never use group checks inside a field.

For a quote, adapt this pattern to the requested inputs and price rule.
Write the first field and the total before notes and actions. Let the
reader review the actual choices. Send only on explicit request. A local
form needs no submit button. Use the actions page for installed commands.

```a2ui render
root = Column([quantity, total, express, message, review, actions])
$/draft/copies = 1
$/draft/rush = false
quantity = NumberField("Copies",$/draft/copies,1,50)
amount = add(multiply($/draft/copies,2),select($/draft/rush,4,0))
total = Metric("Print cost",amount,"credits")
express = Switch("Rush order (+4 credits)",$/draft/rush)
$/draft/note = ""
message = TextField("Instructions",$/draft/note,?required($/draft/note,"Add instructions."))
review = Facts([{label:"Copies",value:$/draft/copies},{label:"Service",value:select($/draft/rush,"Rush","Standard")},{label:"Instructions",value:$/draft/note}])
actions = Row([send, reset])
sendLabel = Text("Send choices to chat")
send = Button(sendLabel,"primary",Event("followup",{message:"Review print choices",payload:{copies:$/draft/copies,rush:$/draft/rush,note:$/draft/note,credits:amount}}),?areComponentsValid(["quantity","express","message"],"Check the order."))
resetLabel = Text("Reset")
reset = Button(resetLabel,action=Event("resetDraft"))
```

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
