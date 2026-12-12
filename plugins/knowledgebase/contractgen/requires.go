// Knowledgebase embeds the Research Artifact types in its own schema. Copy
// the provider definition with its constraints for standalone author builds.
package main

//go:generate cp ../../deliverables/contracts/research-artifact.json ../package/io.github.tangerg.flame/contracts/research-artifact.generated.json
//go:generate cp ../../deliverables/contracts/research-artifact.json ../contracts/researchartifact/descriptor.generated.json
//go:generate sh -c "(printf '%s\n' '// Code generated from the Deliverables research artifact contract. DO NOT EDIT.'; cat ../../deliverables/contractgen/researchartifact/contract.go) > ../contracts/researchartifact/contract.generated.go"
