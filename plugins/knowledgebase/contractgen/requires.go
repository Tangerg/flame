// The contract generator also pulls the provider contracts that Knowledgebase's
// declaration requires. Each provider publishes only its own descriptor; this
// consumer decides which ones it copies. The author export omits this package
// and freezes the pulled copies.
//
// The Go bindings copy the provider definition verbatim rather than generating
// them from the descriptor: Knowledgebase embeds those types in its own
// model-facing schema, and a descriptor projection would drop their constraints.

package main

//go:generate cp ../../deliverables/contracts/research-artifact.json ../package/io.github.tangerg.flame/contracts/research-artifact.generated.json
//go:generate cp ../../deliverables/contracts/research-artifact.json ../contracts/researchartifact/descriptor.generated.json
//go:generate sh -c "(printf '%s\n' '// Code generated from the Deliverables research artifact contract. DO NOT EDIT.'; cat ../../deliverables/contractgen/researchartifact/contract.go) > ../contracts/researchartifact/contract.generated.go"
//go:generate cp ../../analysis/contracts/quotes/descriptor.generated.json ../package/io.github.tangerg.flame/contracts/quotes.generated.json
//go:generate cp ../../analysis/contracts/quotes/descriptor.generated.json ../contracts/quotes/descriptor.generated.json
//go:generate sh -c "(printf '%s\n' '// Code generated from the Analysis quote contract. DO NOT EDIT.'; cat ../../analysis/contracts/quotes/contract.go) > ../contracts/quotes/contract.generated.go"
