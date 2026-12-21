module github.com/Tangerg/flame/examples/plugins/reviews/backend

go 1.27.5

require (
	github.com/Tangerg/flame/sdk/go v0.0.0
	github.com/Tangerg/frame v0.29.0
	github.com/Tangerg/scope/core v0.81.0
	github.com/Tangerg/scope/jsonschema v0.81.0
)

require (
	github.com/Tangerg/go-sdk v1.9.1-scope.14 // indirect
	github.com/Tangerg/scope/httpguard v0.81.0 // indirect
	github.com/Tangerg/sse v0.4.0 // indirect
	github.com/bahlo/generic-list-go v0.2.0 // indirect
	github.com/buger/jsonparser v1.7.0 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/invopop/jsonschema v0.14.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/pb33f/go-yaml v0.2.0 // indirect
	github.com/pb33f/ordered-map/v2 v2.3.2 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/samber/lo v1.53.0 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	modernc.org/libc v1.83.3 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.2 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

tool github.com/Tangerg/frame/cmd/frame

replace github.com/Tangerg/flame/sdk/go => ../../../../sdk/go
