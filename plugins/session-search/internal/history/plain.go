package history

import (
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// Plain is what a reader sees of a Markdown text.
func Plain(content string) string {
	source := []byte(content)
	var seen strings.Builder
	_ = ast.Walk(markdown.Parse(text.NewReader(source)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if node.Type() == ast.TypeBlock {
				seen.WriteByte('\n')
			}
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *ast.Text:
			seen.Write(node.Value(source))
			if node.SoftLineBreak() || node.HardLineBreak() {
				seen.WriteByte('\n')
			}
		case *ast.String:
			seen.Write(node.Value)
		case *ast.AutoLink:
			seen.Write(node.Label(source))
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			seen.Write(node.Lines().Value(source))
		}
		return ast.WalkContinue, nil
	})
	return seen.String()
}
