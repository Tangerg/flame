package main

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
)

var errHumanRequired = errors.New("knowledge base: a person must submit this change")
var errReadSelection = errors.New("knowledge base: select either a page or an exact range within one page")
var errReadLimit = errors.New("knowledge base: the selection is too long for one read")
var errEmbedding = errors.New("knowledge base: the embedding model did not answer")

var errInvalidProject = errors.New("knowledge base: invalid project id")
var errInvalidSearch = fmt.Errorf("knowledge base: the query must be 1 to %d characters, not blank, with 1 to %d results", knowledge.MaxQueryRunes, knowledge.MaxResults)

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
		{knowledge.ErrInvalidIndex, "invalid_index"}, {knowledge.ErrEmbeddingSpace, "embedding_space_changed"}, {errEmbedding, "embedding_failed"},
		{errPDFTruncated, "pdf_text_truncated"}, {knowledge.ErrPDFProject, "pdf_project"}, {knowledge.ErrPDFTextRequired, "pdf_text_required"},
	} {
		if errors.Is(err, failure.cause) {
			return failure.code, true
		}
	}
	return "", false
}
