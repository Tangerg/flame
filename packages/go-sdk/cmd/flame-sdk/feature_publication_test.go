package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/plugin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestFeatureDescriptorCannotBecomeAnArtifact(t *testing.T) {
	payload := publicationDescriptor(t)
	for _, test := range []struct {
		name string
		link bool
	}{
		{name: "direct path"},
		{name: "hard link", link: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			input := filepath.Join(root, "author.json")
			if err := os.WriteFile(input, payload.Bytes(), 0600); err != nil {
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
	capability, err := plugin.ModelSelectionContract()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := framevalue.EncodeJSON(capability.Descriptor())
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestFeaturePublicationStagesEveryArtifactBeforeReplacingOutputs(t *testing.T) {
	root := t.TempDir()
	input, out := filepath.Join(root, "feature.json"), filepath.Join(root, "published")
	if err := os.WriteFile(input, publicationDescriptor(t).Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	old := []byte("previous capability")
	target := filepath.Join(out, "capability.generated.json")
	if err := os.WriteFile(target, old, 0600); err != nil {
		t.Fatal(err)
	}
	if err := runFeature([]string{"--feature", input, "--out", out, "--go-out", filepath.Join(input, "invalid.go"), "--go-package", "fixture"}); err == nil {
		t.Fatal("unwritable output accepted")
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, old) {
		t.Fatalf("previous capability changed: %q %v", got, err)
	}
}

func TestFeaturePublicationRefusesTwoOwnersForAnAliasedOutput(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "published")
	if err := os.Mkdir(output, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(directory, "alias")
	if err := os.Symlink(output, alias); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links are unavailable: %v", err)
		}
		t.Fatal(err)
	}
	source := filepath.Join(directory, "input.json")
	if err := os.WriteFile(source, publicationDescriptor(t).Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runFeature([]string{"--feature", source, "--out", output, "--go-out", filepath.Join(alias, "schema.json"), "--go-package", "fixture"}); err == nil {
		t.Fatal("two names for one physical output were accepted")
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("aliased output published a partial feature: %v %v", entries, err)
	}
}
