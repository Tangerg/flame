package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestFeatureDescriptorCannotBecomeAnArtifact(t *testing.T) {
	payload := publicationDescriptor(t)
	for _, test := range []struct {
		name string
		link bool
	}{
		{name: "direct_path"},
		{name: "hard_link", link: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			input := filepath.Join(root, "author.json")
			if err := os.WriteFile(input, payload.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			target := input
			if test.link {
				target = filepath.Join(root, "linked.go")
				if err := os.Link(input, target); err != nil {
					t.Fatal(err)
				}
			}
			out := filepath.Join(root, "published")
			if err := runFeature([]string{
				"--feature", input, "--out", out, "--go-out", target, "--go-package", "fixture",
			}); err == nil {
				t.Fatal("the generator accepted its input as an output")
			}
			for _, file := range []string{input, target} {
				got, err := os.ReadFile(file)
				if err != nil || !bytes.Equal(got, payload.Bytes()) {
					t.Fatalf("the descriptor at %s was changed: %v", file, err)
				}
			}
			if _, err := os.Lstat(filepath.Join(out, "capability.generated.json")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("refused generation published a capability: %v", err)
			}
		})
	}
}

func publicationDescriptor(t *testing.T) framevalue.JSON {
	t.Helper()
	capability, err := pluginsdk.ModelSelectionContract()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := framevalue.EncodeJSON(capability.Descriptor())
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
