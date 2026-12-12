module github.com/Tangerg/flame/apps/desktop

go 1.27.5

require (
	github.com/Tangerg/flame/packages/local-runtime v0.0.0
	github.com/Tangerg/flame/sdk/go v0.0.0
	github.com/Tangerg/scope/httpguard v0.69.0
	github.com/wailsapp/wails/v3 v3.1.0
	golang.org/x/sys v0.50.0
	golang.org/x/tools v0.53.1-0.20261126161324-9b1bd87ef490
)

require (
	git.sr.ht/~jackmordaunt/go-toast/v2 v2.0.3 // indirect
	github.com/Tangerg/frame v0.16.0 // indirect
	github.com/Tangerg/scope/jsonschema v0.69.0 // indirect
	github.com/bahlo/generic-list-go v0.2.0 // indirect
	github.com/buger/jsonparser v1.6.1 // indirect
	github.com/coder/websocket v1.8.16 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.4 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/invopop/jsonschema v0.14.0 // indirect
	github.com/pb33f/go-yaml v0.2.0 // indirect
	github.com/pb33f/ordered-map/v2 v2.3.2 // indirect
	github.com/samber/lo v1.53.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/Tangerg/flame/packages/local-runtime => ../../packages/local-runtime

replace github.com/Tangerg/flame/sdk/go => ../../sdk/go
