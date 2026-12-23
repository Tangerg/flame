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

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - checks: A list of validation check rules to perform on the component.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• CheckBox(label, value, weight? (static), disabled?, visible?, checks? (static))
  - label: The text to display next to the checkbox.
  - value: The current state of the checkbox (true for checked, false for unchecked).
• ChoicePicker(label?, variant? (static), options (static), value, displayStyle? (static), filterable? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The label for the group of options.
  - variant: A hint for how the choice picker should be displayed and behave. Must be one of: 'multipleSelection', 'mutuallyExclusive'
  - options: The list of available options to choose from.
    List of maps keys:
    * label - The text to display for this option.
    * value - The stable value associated with this option.
  - value: The list of currently selected values. This should be bound to a string array in the data model.
  - displayStyle: The display style of the component. Must be one of: 'checkbox', 'chips'
  - filterable: If true, displays a search input to filter the options.
• DateTimeInput(value, enableDate (static), enableTime (static), min?, max?, label?, weight? (static), disabled?, visible?, checks? (static))
  - value: The selected date and/or time value in ISO 8601 format. If not yet set, initialize with an empty string.
  - enableDate: Enable a date. At least one of enableDate and enableTime must be true.
  - enableTime: Enable a local time.
  - min: The minimum allowed date/time in ISO 8601 format.
  - max: The maximum allowed date/time in ISO 8601 format.
  - label: The text label for the input field.
• NumberField(label, value, min (static), max (static), weight? (static), disabled?, visible?, checks? (static))
  - label: Represents a string
  - value: A bounded whole-number count below /draft.
• Switch(label, value, weight? (static), disabled?, visible?, checks? (static))
  - label: The text to display next to the checkbox.
  - value: The current state of the checkbox (true for checked, false for unchecked).
• TextField(label, value, placeholder?, variant? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The text label for the input field.
  - value: The value of the text field.
  - placeholder: The placeholder text for the input field.
  - variant: Number inputs edit strings. Never request secrets. Must be one of: 'longText', 'number', 'shortText'

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• addDays(date, days)
  - Description: Shift an ISO calendar date by a whole number of days.
  - date: Represents a string
• and(values)
  - Description: Performs a logical AND operation on a list of boolean values.
  - values: The list of boolean values to evaluate.
• areComponentsValid(componentIds)
  - Description: Check the named inputs in the current data scope, including unfinished edits. Use their IDs as strings.
• contains(items, value)
  - Description: Check whether the array contains the exact value.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - value: A value that can be a literal, a path, or a function call returning any type.
• dateEquals(a, b)
  - Description: Compare ISO calendar dates (YYYY-MM-DD).
  - a: Represents a string
  - b: Represents a string
• dateIsBefore(a, b)
  - Description: Compare ISO calendar dates (YYYY-MM-DD).
  - a: Represents a string
  - b: Represents a string
• dateIsBeforeOrEqual(a, b)
  - Description: Compare ISO calendar dates (YYYY-MM-DD).
  - a: Represents a string
  - b: Represents a string
• daysBetween(a, b)
  - Description: Signed calendar days from a to b, or null for invalid dates.
  - a: Represents a string
  - b: Represents a string
• email(value)
  - Description: Checks that the value is a valid email address.
• formatDate(value, format)
  - Description: Formats a timestamp into a string using a pattern.
  - value: The date to format.
  - format: A Unicode TR35 date pattern string.

Token Reference:
- Year: 'yy' (26), 'yyyy' (2026)
- Month: 'M' (1), 'MM' (01), 'MMM' (Jan), 'MMMM' (January)
- Day: 'd' (1), 'dd' (01), 'E' (Tue), 'EEEE' (Tuesday)
- Hour (12h): 'h' (1-12), 'hh' (01-12) - requires 'a' for AM/PM
- Hour (24h): 'H' (0-23), 'HH' (00-23) - Military Time
- Minute: 'mm' (00-59)
- Second: 'ss' (00-59)
- Period: 'a' (AM/PM)

Examples:
- 'MMM dd, yyyy' -> 'Jan 16, 2026'
- 'HH:mm' -> '14:30' (Military)
- 'h:mm a' -> '2:30 PM'
- 'EEEE, d MMMM' -> 'Friday, 16 January'
• formatString(value)
  - Description: Interpolate paths such as ${/draft/name} in a string.
• length(value, min?, max?)
  - Description: Checks string length constraints.
  - min: The minimum allowed length.
  - max: The maximum allowed length.
• not(value)
  - Description: Performs a logical NOT operation on a boolean value.
  - value: The boolean value to negate.
• numeric(value, min?, max?)
  - Description: Checks numeric range constraints.
  - min: The minimum allowed value.
  - max: The maximum allowed value.
• or(values)
  - Description: Performs a logical OR operation on a list of boolean values.
  - values: The list of boolean values to evaluate.
• regex(value, pattern)
  - Description: Checks that the value matches a regular expression string.
  - pattern: The regular expression to search for in the value. Uses the A2UI regex dialect: a portable subset of ECMAScript pattern syntax in Unicode mode with no flags. Matching is case-sensitive, '.' excludes line terminators, and '^' and '$' match only at the ends of the value. Backreferences, lookbehind, named groups and '\p{...}' are not allowed. Patterns longer than 256 code points or that could backtrack catastrophically are rejected.
