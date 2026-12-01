package main

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/plugins/knowledgebase/contracts/quotes"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
)

var errAnalysisUnavailable = errors.New("knowledge base: enable and select an Analysis installation to compare supplier quotes")
var errQuoteSelection = errors.New("knowledge base: choose a label, a complete price field and separate terms evidence from the same material revision for each offer")

func (l *library) compareQuotes(ctx context.Context, input wire.QuoteComparisonInput) (wire.QuoteComparison, error) {
	var empty wire.QuoteComparison
	if err := requireProject(input.Project); err != nil {
		return empty, err
	}
	binding, ok := l.dependency(quotes.Export, input.AnalysisInstallation)
	if !ok {
		return empty, errAnalysisUnavailable
	}
	view := wire.QuoteComparison{Basis: input.Basis, Rows: make([]wire.SupplierComparison, len(input.Offers))}
	calculation := quotes.Input{Basis: input.Basis}
	positions := make([]int, 0, len(input.Offers))
	err := l.store.db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		for index, offer := range input.Offers {
			price, terms := offer.Price, offer.TermsSource
			if strings.TrimSpace(offer.Label) == "" || price.FirstLine != price.LastLine || price.FirstColumn == 0 ||
				terms.DocumentID != price.DocumentID || terms.Revision != price.Revision {
				return errQuoteSelection
			}
			row := &view.Rows[index]
			row.Label, row.State = offer.Label, wire.ClaimUnavailable
			current, original, err := l.store.resolveSource(ctx, input.Project, price.DocumentID, price.Revision)
			if errors.Is(err, knowledge.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			evidence, ok := original.evidence(current, price, knowledge.SourceRange.FieldExcerpt)
			if !ok {
				return errQuoteSelection
			}
			termsEvidence, ok := original.evidence(current, terms, knowledge.SourceRange.FieldExcerpt)
			if !ok || !hasSeparateTerms(evidence, termsEvidence) {
				return errQuoteSelection
			}
			row.Evidence = &evidence
			row.TermsEvidence = &termsEvidence
			if evidence.NeedsRecheck || termsEvidence.NeedsRecheck {
				row.State = wire.ClaimRecheck
				continue
			}
			row.State = wire.ClaimCurrent
			calculation.Quotes = append(calculation.Quotes, quotes.Quote{Price: evidence.Excerpt, Terms: offer.Terms})
			positions = append(positions, index)
		}
		return nil
	})
	if err != nil || len(positions) == 0 {
		return view, err
	}
	published, normalize, err := quotes.Contract()
	if err != nil {
		return empty, err
	}
	result, err := callDependency(ctx, binding, published, normalize, calculation)
	if err != nil {
		return empty, err
	}
	if len(result.Lines) != len(positions) {
		return empty, errors.New("knowledge base: Analysis returned the wrong number of quote results")
	}
	for index, position := range positions {
		view.Rows[position].Calculation = &result.Lines[index]
	}
	view.Rule = result.Rule
	if len(positions) == len(view.Rows) {
		view.Summary = result.Summary
	}
	return view, nil
}

func hasSeparateTerms(price, terms wire.ClaimEvidence) bool {
	text := strings.TrimSpace(terms.Excerpt)
	if text == "" {
		return false
	}
	return text != strings.TrimSpace(price.Excerpt) || terms.FirstContentPosition(terms.Excerpt) != price.FirstContentPosition(price.Excerpt)
}
