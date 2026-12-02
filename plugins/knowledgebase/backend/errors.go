package main

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
)

var errHumanRequired = errors.New("knowledge base: a person must submit this change")
var errReadSelection = errors.New("knowledge base: select either a page or an exact range within one page")
var errReadLimit = errors.New("knowledge base: source selection exceeds the Tool's read limit")

var errInvalidProject = errors.New("knowledge base: provide a valid Project ID")
var errInvalidSearch = fmt.Errorf("knowledge base: enter a nonblank query of at most %d characters and request 1 to %d results", knowledge.MaxQueryRunes, knowledge.MaxResults)

func requireProject(project string) error {
	if _, err := identity.ParseProject(project); err != nil {
		return errInvalidProject
	}
	return nil
}

func classify(err error) (string, bool) {
	if errors.Is(err, errStoredDocument) {
		return "", false
	}
	for _, failure := range []struct {
		cause error
		code  string
	}{
		{errInvalidProject, "invalid_project"}, {errInvalidSearch, "invalid_search"},
		{errClaimInvalid, "invalid_claim"}, {errWorkInvalid, "invalid_work"}, {errHumanRequired, "not_allowed"}, {knowledge.ErrInvalidDocument, "invalid_document"}, {knowledge.ErrRevisionConflict, "revision_conflict"},
		{knowledge.ErrCapacity, "capacity"}, {knowledge.ErrNotFound, "not_found"},
		{knowledge.ErrRetired, "retired_document"},
		{errReadSelection, "invalid_read_selection"}, {errReadLimit, "read_limit"},
		{knowledge.ErrTableSelection, "invalid_table_selection"},
		{knowledge.ErrInvalidIndex, "invalid_index"}, {knowledge.ErrEmbeddingSpace, "embedding_space_changed"},
		{errPDFTruncated, "pdf_text_truncated"}, {knowledge.ErrPDFProject, "pdf_project"}, {knowledge.ErrPDFTextRequired, "pdf_text_required"},
		{errAnalysisUnavailable, "analysis_unavailable"}, {errQuoteSelection, "invalid_quote_selection"},
	} {
		if errors.Is(err, failure.cause) {
			return failure.code, true
		}
	}
	return "", false
}
