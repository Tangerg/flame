package main

import (
	"errors"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

func main() { plugincontract.Publish(define) }

func define() (*plugincontract.Capability, error) {
	importMethod, err := frame.NewTypedMethod[wire.ImportInput, knowledge.Header](frame.MethodConfig{Name: "flame.knowledgebase/import.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Import or replace a user document and its embedding index at the inspected revision; use zero for a new document. A document with a project is visible only within that Project."})
	if err != nil {
		return nil, err
	}
	importPDF, pdfErr := frame.NewTypedMethod[wire.ImportPDFInput, knowledge.Header](frame.MethodConfig{
		Name: wire.ImportPDF, Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Index a Project PDF from an exact Deliverables render. Supply firstPageText to transcribe page 1 when the render has no readable text.",
	})
	correctPDF, correctionErr := frame.NewTypedMethod[wire.CorrectPDFInput, knowledge.Header](frame.MethodConfig{
		Name: wire.CorrectPDF, Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Correct one inspected page at its current material revision and retain the exact native PDF and render reference.",
	})
	if err := errors.Join(pdfErr, correctionErr); err != nil {
		return nil, err
	}
	reindexMethod, err := frame.NewTypedMethod[wire.DocumentInput, knowledge.Header](frame.MethodConfig{Name: "flame.knowledgebase/reindex.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Rebuild an existing document's embedding index from its stored original text at the inspected revision through the configured embedding role."})
	if err != nil {
		return nil, err
	}
	deleteMethod, err := frame.NewTypedMethod[wire.DocumentInput, bool](frame.MethodConfig{Name: "flame.knowledgebase/delete.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Delete a document and its index at the inspected revision."})
	if err != nil {
		return nil, err
	}
	listMethod, err := frame.NewTypedMethod[wire.ListInput, []knowledge.Summary](frame.MethodConfig{Name: "flame.knowledgebase/list.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "List the indexed user documents visible to the caller with their revisions and PDF pages still missing text."})
	if err != nil {
		return nil, err
	}
	searchMethod, err := frame.NewTypedMethod[wire.SearchInput, []knowledge.Match](frame.MethodConfig{Name: wire.Search, Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Retrieve cited chunks with their starting page, line and Unicode code-point column from indexed documents visible to the caller."})
	if err != nil {
		return nil, err
	}
	readMethod, err := frame.NewTypedMethod[wire.ReadInput, wire.DocumentRead](frame.MethodConfig{Name: wire.Read, Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Inspect an original at the current or retained revision. Omit page and range for the overview and extraction gaps. Specify a page or a range of numbered lines within one page for text. A range can select inclusive Unicode code-point columns on one line."})
	if err != nil {
		return nil, err
	}
	readTable, err := frame.NewTypedMethod[wire.TableInput, wire.TableRead](frame.MethodConfig{
		Name: wire.ReadTable, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read a table across selected line ranges of an exact material revision. Choose the header line and inspect cited cells and unaligned rows.",
	})
	if err != nil {
		return nil, err
	}
	compareQuotes, err := frame.NewTypedMethod[wire.QuoteComparisonInput, wire.QuoteComparison](frame.MethodConfig{
		Name: wire.CompareQuotes, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Compare supplier offers in a Project from exact price and terms evidence and the confirmed normalization inputs. Stale or unavailable evidence withdraws the affected calculation and the group summary.",
	})
	if err != nil {
		return nil, err
	}
	moveMethod, err := frame.NewTypedMethod[wire.MoveInput, knowledge.Header](frame.MethodConfig{
		Name: "flame.knowledgebase/move.v1", Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Move an inspected material to another Project without re-embedding its content. This withdraws access from the original Project.",
	})
	if err != nil {
		return nil, err
	}
	claimAccept, err := frame.NewTypedMethod[wire.ClaimAcceptInput, wire.ClaimReceipt](frame.MethodConfig{
		Name: "flame.knowledgebase/accept-claim.v1", Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Accept an exact research statement and reason with validated citations in one Project.",
	})
	if err != nil {
		return nil, err
	}
	claimRead, err := frame.NewTypedMethod[wire.ClaimReadInput, wire.ClaimRead](frame.MethodConfig{
		Name: "flame.knowledgebase/read-claim.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read a retained research decision with exact source citations, checking current Project access and changes to each cited selection.",
	})
	if err != nil {
		return nil, err
	}
	claimList, err := frame.NewTypedMethod[wire.ProjectScope, []wire.ClaimSummary](frame.MethodConfig{
		Name: "flame.knowledgebase/list-claims.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "List a Project's latest research decisions and current evidence status.",
	})
	if err != nil {
		return nil, err
	}
	acceptWork, e1 := frame.NewTypedMethod[wire.WorkAccept, wire.WorkReceipt](frame.MethodConfig{
		Name: wire.AcceptWork, Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Accept a reusable method version, current claim revisions, and exact native Project deliverable bytes.",
	})
	readWork, e2 := frame.NewTypedMethod[wire.WorkRead, wire.WorkView](frame.MethodConfig{
		Name: wire.ReadWork, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Read the Work's original method, claim revisions and native evidence. Its status reflects current Project access and whether evidence or the deliverable needs recheck.",
	})
	listWork, e3 := frame.NewTypedMethod[wire.ProjectScope, []wire.WorkReceipt](frame.MethodConfig{
		Name: wire.ListWork, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "List saved Work identities and immutable method versions in one Project.",
	})
	if err := errors.Join(e1, e2, e3); err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{Reference: "flame.knowledgebase.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation}, importMethod.Descriptor(), importPDF.Descriptor(), correctPDF.Descriptor(), reindexMethod.Descriptor(), deleteMethod.Descriptor(), listMethod.Descriptor(), readMethod.Descriptor(), readTable.Descriptor(), compareQuotes.Descriptor(), searchMethod.Descriptor(), claimAccept.Descriptor(), claimRead.Descriptor(), claimList.Descriptor(), moveMethod.Descriptor(), acceptWork.Descriptor(), readWork.Descriptor(), listWork.Descriptor())
}
