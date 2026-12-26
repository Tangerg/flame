package main

import (
	"context"

	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
)

func (l *library) readTable(ctx context.Context, input wire.TableInput) (wire.TableRead, error) {
	source, err := l.store.readSource(ctx, input.Project, input.ID, input.Revision)
	if err != nil {
		return wire.TableRead{}, err
	}
	table, err := knowledge.ReadTable(source.Content().Text, input.TableSelection)
	if err != nil {
		return wire.TableRead{}, err
	}
	return wire.TableRead{Document: source.Header(), Table: table}, nil
}
