package builtin

import "github.com/Tangerg/flame/sdk/go/duration"

const ShellAutoBackgroundSeconds duration.PositiveSeconds = 60

type ShellArguments struct {
	Command                    string                         `json:"command" jsonschema:"minLength=1" jsonschema_description:"Command line to run. Each call starts a fresh shell, so chain dependent steps with && in one command."`
	Description                string                         `json:"description" jsonschema:"minLength=1,maxLength=120" jsonschema_description:"Short label of what the command does, shown while it runs. Write it in the user's language. Describe its purpose; do not repeat the command or predict its result."`
	TimeoutMillis              *duration.PositiveMilliseconds `json:"timeout_millis,omitzero" jsonschema_description:"Stop the command after this many milliseconds. Omit for no time limit."`
	RunInBackground            bool                           `json:"run_in_background,omitzero" jsonschema_description:"Start the command in the background and return its shell_id at once. Use it for servers, watchers and other long-running processes."`
	AutoBackgroundAfterSeconds *duration.PositiveSeconds      `json:"auto_background_after_seconds,omitzero" jsonschema_description:"Seconds to wait before a still-running command moves to the background."`
}
