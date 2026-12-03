// Package contractgen pulls the provider contracts that the Deliverables
// declaration requires and publishes the Research Artifact contract that
// Deliverables implements. The author export omits this package and freezes
// the pulled copies.
package contractgen

//go:generate cp ../../analysis/package/io.github.tangerg.flame/contracts/capability.generated.json ../package/io.github.tangerg.flame/sales-analysis/analysis.generated.json
//go:generate cp ../../analysis/package/io.github.tangerg.flame/contracts/methods.generated.ts ../contracts/analysis.generated.ts
