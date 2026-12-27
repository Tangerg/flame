export const en = {
  title: "Background work",
  "project.none": "Open background work from a project",
  "read.failed": "Background work couldn’t be read",
  changed:
    "These settings have just been changed elsewhere. The latest ones are shown.",
  allow: "Allow background runs",
  "allow.hint":
    "Plugins such as schedules and file watch may start runs in this project on their own.",
  "allow.paused":
    "New runs wait until you allow them again. Runs under way continue.",
  "limits.active": "At the same time",
  "limits.daily": "Per day",
  "limits.resets": "Counts again from {{time}}",
  "limits.reached": "Limit reached",
  "limits.change": "Change limits",
  "limits.description":
    "Once a limit is reached, new runs wait for their turn.",
  "limits.most": "{{most}} at most",
  "limits.active.fewer": "Decrease the concurrent run limit",
  "limits.active.more": "Increase the concurrent run limit",
  "limits.daily.fewer": "Decrease the daily run limit",
  "limits.daily.more": "Increase the daily run limit",
  "limits.changed":
    "The limits changed while you were editing. Saving again replaces that change.",
  "limits.saved": "Limits saved.",
  runs: "Background runs",
  "runs.empty": "No background runs yet",
  "runs.emptyHint":
    "What schedules and file watch start in this project is listed here.",
  "event.schedule": "Schedule",
  "event.filewatch": "File watch",
  "run.running": "Running",
  "run.waiting": "Needs input",
  "run.failed": "Failed",
  "run.timedOut": "Timed out",
  "run.canceled": "Canceled",
  "run.lost": "Lost",
} as const;
