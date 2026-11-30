package main

import (
	"context"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
)

func (l *library) readTable(ctx context.Context, input wire.TableInput) (wire.TableRead, error) {
	source, err := l.read(ctx, wire.ReadInput{ID: input.ID, Revision: input.Revision, Project: input.Project})
	if err != nil {
		return wire.TableRead{}, err
	}
	table, err := knowledge.ReadTable(source.Text, input.TableSelection)
	if err != nil {
		return wire.TableRead{}, err
	}
	return wire.TableRead{Document: source.Document, Table: table}, nil
}
