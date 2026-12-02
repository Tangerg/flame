package terminal

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestReaderIgnoresLateSearchLimitAfterDocumentChanges(t *testing.T) {
	content := base.NewTranscript(base.TranscriptConfig{Key: "reader", MaxItems: 1})
	root, err := scene.NewRoot(scene.RootConfig{Element: content.Element()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(root.Close)
	reader := &readerPane{content: content, search: newReadingSearch()}
	t.Cleanup(reader.search.Close)
	block := func(value string) *text.Block {
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of(value, grid.Style{})}, Wrap: true})
	}
	item, err := content.Add(block(strings.Repeat("x", 10_001)))
	if err != nil {
		t.Fatal(err)
	}
	surface := grid.NewSurface(80, 4)
	commit := func(sequence uint64) {
		t.Helper()
		frame, err := root.Prepare(surface.View())
		if err != nil {
			t.Fatal(err)
		}
		frame.Commit(sequence)
		root.Wrote(sequence)
	}
	commit(1)
	reader.Find("x")
	scan := func() readingSearchResult {
		reader.search.submit(content.Layout())
		select {
		case result := <-reader.search.results:
			return result
		case <-t.Context().Done():
			t.Fatal("search did not finish")
			return readingSearchResult{}
		}
	}
	previous := scan()
	if !errors.Is(previous.Err, base.ErrSearchLimit) {
		t.Fatalf("first scan: %v", previous.Err)
	}
	if accepted, err := reader.search.accept(content, previous); !accepted || !errors.Is(err, base.ErrSearchLimit) {
		t.Fatalf("current document's search: accepted %v, error %v", accepted, err)
	}
	if err := content.Replace(item.ID(), block("x")); err != nil {
		t.Fatal(err)
	}
	commit(2)
	if !reader.search.Current(previous) {
		t.Fatal("the search worker already observed the new document")
	}
	reader.acceptSearch(previous)
	if reader.problem != "" {
		t.Fatalf("late error reached the reader: %s", reader.problem)
	}
	reader.acceptSearch(scan())
	if reader.problem != "" || content.MatchCount(content.Layout()) != 1 {
		t.Fatalf("updated document: problem %q, matches %d", reader.problem, content.MatchCount(content.Layout()))
	}
}
