package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/knowledgebase/backend/cmd/contracts | go run github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk contract --model-contract context > ../../package/io.github.tangerg.flame/contracts/context.generated.json"

import (
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	published "github.com/Tangerg/flame/plugins/knowledgebase/contracts"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
)

type Contracts struct {
	AcceptWork    *pluginmcp.Method[wire.WorkAccept, wire.WorkReceipt]
	ReadWork      *pluginmcp.Method[wire.WorkRead, wire.WorkView]
	ListWork      *pluginmcp.Method[wire.ListInput, []wire.WorkReceipt]
	Capability    *plugincontract.Capability
	Import        *pluginmcp.Method[wire.ImportInput, knowledge.Header]
	ImportPDF     *pluginmcp.Method[wire.ImportPDFInput, knowledge.Header]
	CorrectPDF    *pluginmcp.Method[wire.CorrectPDFInput, knowledge.Header]
	Reindex       *pluginmcp.Method[wire.DocumentInput, knowledge.Header]
	Delete        *pluginmcp.Method[wire.DocumentInput, bool]
	List          *pluginmcp.Method[wire.ListInput, []knowledge.Header]
	Read          *pluginmcp.Method[wire.ReadInput, wire.DocumentRead]
	ReadTable     *pluginmcp.Method[wire.TableInput, wire.TableRead]
	CompareQuotes *pluginmcp.Method[wire.QuoteComparisonInput, wire.QuoteComparison]
	Search        *pluginmcp.Method[wire.SearchInput, []knowledge.Match]
	AcceptClaim   *pluginmcp.Method[wire.ClaimAcceptInput, wire.ClaimReceipt]
	Move          *pluginmcp.Method[wire.MoveInput, knowledge.Header]
	ReadClaim     *pluginmcp.Method[wire.ClaimReadInput, wire.ClaimRead]
	ListClaims    *pluginmcp.Method[wire.ListInput, []wire.ClaimSummary]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := pluginmcp.NewMethodSet(capability)
	c := Contracts{
		AcceptWork:    pluginmcp.Implement[wire.WorkAccept, wire.WorkReceipt](methods, wire.AcceptWork),
		ReadWork:      pluginmcp.Implement[wire.WorkRead, wire.WorkView](methods, wire.ReadWork),
		ListWork:      pluginmcp.Implement[wire.ListInput, []wire.WorkReceipt](methods, wire.ListWork),
		Capability:    capability,
		AcceptClaim:   pluginmcp.Implement[wire.ClaimAcceptInput, wire.ClaimReceipt](methods, published.AcceptClaimV1Method),
		Move:          pluginmcp.Implement[wire.MoveInput, knowledge.Header](methods, published.MoveV1Method),
		ReadClaim:     pluginmcp.Implement[wire.ClaimReadInput, wire.ClaimRead](methods, published.ReadClaimV1Method),
		ListClaims:    pluginmcp.Implement[wire.ListInput, []wire.ClaimSummary](methods, published.ListClaimsV1Method),
		Import:        pluginmcp.Implement[wire.ImportInput, knowledge.Header](methods, published.ImportV1Method),
		ImportPDF:     pluginmcp.Implement[wire.ImportPDFInput, knowledge.Header](methods, wire.ImportPDF),
		CorrectPDF:    pluginmcp.Implement[wire.CorrectPDFInput, knowledge.Header](methods, wire.CorrectPDF),
		Reindex:       pluginmcp.Implement[wire.DocumentInput, knowledge.Header](methods, published.ReindexV1Method),
		Delete:        pluginmcp.Implement[wire.DocumentInput, bool](methods, published.DeleteV1Method),
		List:          pluginmcp.Implement[wire.ListInput, []knowledge.Header](methods, published.ListV1Method),
		Search:        pluginmcp.Implement[wire.SearchInput, []knowledge.Match](methods, published.SearchV1Method),
		Read:          pluginmcp.Implement[wire.ReadInput, wire.DocumentRead](methods, published.ReadV1Method),
		ReadTable:     pluginmcp.Implement[wire.TableInput, wire.TableRead](methods, wire.ReadTable),
		CompareQuotes: pluginmcp.Implement[wire.QuoteComparisonInput, wire.QuoteComparison](methods, wire.CompareQuotes),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
