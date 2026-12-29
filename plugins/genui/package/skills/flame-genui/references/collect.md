# Collect and validate input

Use persistent labels with units. Group related short fields together.
Explain how to fix a failed check at the field. Name the effect of a
submit button. A local preview needs no submit.

Keep only the requested fields and constraints. For a single note the
whole form can be the note and one button. Put each check on its
field once. Separate checks with commas like any other arguments.
The button's `?areComponentsValid` disables submission until those fields
are valid. Omit `disabled`. Use `?length` only for explicit length limits.
Supply at least one bound. Use `_` to skip the other. The result is a
validation, never a character count. For a followup list the fields
directly in the context map. Close the map before
`userMessage=`. The reader reviews both before sending. Use `resetDraft()`
for a local reset.

```a2ui render
root = Column([note, send])
$/draft/note = ""
note = TextField("Feedback", $/draft/note, ?length($/draft/note,8,_,"Enter at least eight characters."))
send = Button(Text("Send feedback"), variant="primary", action=Event("followup", {note:$/draft/note}, userMessage="Discuss my feedback"), ?areComponentsValid(["note"],"Check your feedback."))
```

For `?areComponentsValid` copy each control ID from the left of `=`.
The switch below has ID `"express"` and stores its value at `$/draft/rush`.
List exactly the inputs the button needs in its scope, including hidden
ones. Never use group checks inside a field.

Start quotes with the first control and the full amount. Initialize every
price condition before computing it. Add notes and review last. Local
validation and reset need no other tools. Sending choices to chat uses
the built-in followup below and needs no operation discovery. Include
it only on request. Use the actions page for external services.

```a2ui render
root = Column([quantity, total, express, message, review, actions])
$/draft/copies = 1
quantity = NumberField("Copies",$/draft/copies,1,50)
$/draft/rush = false
amount = add(multiply($/draft/copies,2),select($/draft/rush,4,0))
total = Metric("Print cost",amount,"credits")
express = Switch("Rush order (+4 credits)",$/draft/rush)
$/draft/note = ""
message = TextField("Instructions",$/draft/note,?required($/draft/note,"Add instructions."))
review = Facts([{label:"Copies",value:$/draft/copies},{label:"Service",value:select($/draft/rush,"Rush","Standard")},{label:"Instructions",value:$/draft/note}])
actions = Row([send, reset])
send = Button(Text("Send choices to chat"),variant="primary",action=Event("followup", {copies:$/draft/copies,rush:$/draft/rush,note:$/draft/note,credits:amount}, userMessage="Review print choices"),?areComponentsValid(["quantity","express","message"],"Check the order."))
reset = Button(Text("Reset"),action=resetDraft())
```

ChoicePicker binds an array of stable strings even for one selected option.
Use `required` to check for a nonempty selection. For a segmented choice
use "mutuallyExclusive" with "chips".
For long lists use "multipleSelection" or "mutuallyExclusive" with
`filterable=true`. NumberField accepts nonnegative whole counts. For decimal
entry use TextField with `variant="number"` and a string. For DateTimeInput
pass both date and time flags with at least one true. Use local ISO values.

```a2ui render
root = Column([contact, mode, deadline, reminder])
$/draft/email = ""
contact = TextField("Contact email",$/draft/email,?required($/draft/email,"Enter an email."),?email($/draft/email,"Check the address."))
$/draft/mode = ["video"]
$/draft/remind = true
$/draft/date = "2027-03-02"
mode = ChoicePicker("Format", "mutuallyExclusive", [{label:"Video",value:"video"},{label:"In person",value:"room"}], $/draft/mode, displayStyle="chips", ?required($/draft/mode,"Choose a format."))
deadline = DateTimeInput($/draft/date, true, false, label="Date")
reminder = Switch("Include reminder", $/draft/remind)
```

## Additional signatures

Switch(label,value,weight?*,disabled?,visible?) bind value ?checks
ChoicePicker(label?,variant?*,options*,value,displayStyle?*,filterable?*,weight?*,disabled?,visible?) variant="multipleSelection"|"mutuallyExclusive" displayStyle="checkbox"|"chips" bind value ?checks
DateTimeInput(value,enableDate*,enableTime*,min?,max?,label?,weight?*,disabled?,visible?) bind value ?checks
?regex(value,pattern,message?)
?length(value,min?,max?,message?)
?numeric(value,min?,max?,message?)
?email(value,message?)
formatDate(value,format)
and(values)
or(values)
not(value)
dateEquals(a,b)
dateIsBefore(a,b)
dateIsBeforeOrEqual(a,b)
daysBetween(a,b)
addDays(date,days)
areComponentsValid(componentIds)
contains(items,value)
