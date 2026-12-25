// Package firstparty holds the Go projections of the first-party plugin
// contracts that tooling drives. Each projection is pulled from the plugin's
// published capability descriptor once for the whole tooling module.
package firstparty

//go:generate go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature ../../../plugins/schedules/package/io.github.tangerg.flame/contracts/capability.generated.json --out "" --go-out schedules_contract.generated.go --go-package firstparty --go-prefix Schedules
//go:generate go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature ../../../plugins/guardrails/package/io.github.tangerg.flame/contracts/capability.generated.json --out "" --go-out guardrails_contract.generated.go --go-package firstparty --go-prefix Guardrails
//go:generate go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature ../../../plugins/memory/package/io.github.tangerg.flame/contracts/capability.generated.json --out "" --go-out memory_contract.generated.go --go-package firstparty --go-prefix Memory
//go:generate go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature ../../../plugins/usagereports/package/io.github.tangerg.flame/contracts/capability.generated.json --out "" --go-out usagereports_contract.generated.go --go-package firstparty --go-prefix UsageReports
