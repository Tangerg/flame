package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/knowledgebase/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract --model-contract context > ../../package/io.github.tangerg.flame/contracts/context.generated.json"

import (
	published "github.com/Tangerg/flame/plugins/knowledgebase/contracts"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Contracts struct {
	AcceptWork    frame.TypedMethod[wire.WorkAccept, wire.WorkReceipt]
	ReadWork      frame.TypedMethod[wire.WorkRead, wire.WorkView]
	ListWork      frame.TypedMethod[wire.ProjectScope, []wire.WorkReceipt]
	Capability    *plugincontract.Capability
	Import        frame.TypedMethod[wire.ImportInput, knowledge.Header]
	ImportPDF     frame.TypedMethod[wire.ImportPDFInput, knowledge.Header]
	CorrectPDF    frame.TypedMethod[wire.CorrectPDFInput, knowledge.Header]
	Reindex       frame.TypedMethod[wire.DocumentInput, knowledge.Header]
	Delete        frame.TypedMethod[wire.DocumentInput, bool]
	List          frame.TypedMethod[wire.ListInput, []knowledge.Summary]
	Read          frame.TypedMethod[wire.ReadInput, wire.DocumentRead]
	ReadTable     frame.TypedMethod[wire.TableInput, wire.TableRead]
	CompareQuotes frame.TypedMethod[wire.QuoteComparisonInput, wire.QuoteComparison]
	Search        frame.TypedMethod[wire.SearchInput, []knowledge.Match]
	AcceptClaim   frame.TypedMethod[wire.ClaimAcceptInput, wire.ClaimReceipt]
	Move          frame.TypedMethod[wire.MoveInput, knowledge.Header]
	ReadClaim     frame.TypedMethod[wire.ClaimReadInput, wire.ClaimRead]
	ListClaims    frame.TypedMethod[wire.ProjectScope, []wire.ClaimSummary]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(published.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		AcceptWork:    plugincontract.Bind[wire.WorkAccept, wire.WorkReceipt](methods, wire.AcceptWork),
		ReadWork:      plugincontract.Bind[wire.WorkRead, wire.WorkView](methods, wire.ReadWork),
		ListWork:      plugincontract.Bind[wire.ProjectScope, []wire.WorkReceipt](methods, wire.ListWork),
		Capability:    capability,
		AcceptClaim:   plugincontract.Bind[wire.ClaimAcceptInput, wire.ClaimReceipt](methods, published.AcceptClaimV1Method),
		Move:          plugincontract.Bind[wire.MoveInput, knowledge.Header](methods, published.MoveV1Method),
		ReadClaim:     plugincontract.Bind[wire.ClaimReadInput, wire.ClaimRead](methods, published.ReadClaimV1Method),
		ListClaims:    plugincontract.Bind[wire.ProjectScope, []wire.ClaimSummary](methods, published.ListClaimsV1Method),
		Import:        plugincontract.Bind[wire.ImportInput, knowledge.Header](methods, published.ImportV1Method),
		ImportPDF:     plugincontract.Bind[wire.ImportPDFInput, knowledge.Header](methods, wire.ImportPDF),
		CorrectPDF:    plugincontract.Bind[wire.CorrectPDFInput, knowledge.Header](methods, wire.CorrectPDF),
		Reindex:       plugincontract.Bind[wire.DocumentInput, knowledge.Header](methods, published.ReindexV1Method),
		Delete:        plugincontract.Bind[wire.DocumentInput, bool](methods, published.DeleteV1Method),
		List:          plugincontract.Bind[wire.ListInput, []knowledge.Summary](methods, published.ListV1Method),
		Search:        plugincontract.Bind[wire.SearchInput, []knowledge.Match](methods, wire.Search),
		Read:          plugincontract.Bind[wire.ReadInput, wire.DocumentRead](methods, wire.Read),
		ReadTable:     plugincontract.Bind[wire.TableInput, wire.TableRead](methods, wire.ReadTable),
		CompareQuotes: plugincontract.Bind[wire.QuoteComparisonInput, wire.QuoteComparison](methods, wire.CompareQuotes),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
