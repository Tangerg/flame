package filesystem

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNoLinkLeadsAConfinedPathOutOfItsDirectory(t *testing.T) {
	directory, outside := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"moved": filepath.Join(directory, "docs"), "secret": filepath.Join(outside, "key"), "above": "..",
	} {
		if err := os.Symlink(target, filepath.Join(directory, link)); err != nil {
			t.Fatal(err)
		}
	}
	physical, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	for path, relative := range map[string]string{
		"": ".", "docs": "docs", "moved/guide.md": filepath.Join("docs", "guide.md"),
		"above/" + filepath.Base(physical) + "/docs": "docs", filepath.Join(directory, "missing"): "missing",
	} {
		if inside, err := ResolveInside(directory, path); err != nil || inside != (Inside{Directory: physical, Relative: relative}) {
			t.Errorf("ResolveInside(%q) = %+v, %v; want %q", path, inside, err, relative)
		}
	}
	for _, path := range []string{"..", "above", "secret", "docs/../secret", directory + "-other", filepath.Join(outside, "key")} {
		if inside, err := ResolveInside(directory, path); !errors.Is(err, ErrOutside) {
			t.Errorf("ResolveInside(%q) = %+v, %v; want ErrOutside", path, inside, err)
		}
	}
}

func TestResolveFollowsSymlinkBeforeParentTraversal(t *testing.T) {
	root := t.TempDir()
	targetParent := t.TempDir()
	target := filepath.Join(targetParent, "nested")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	physicalParent, err := filepath.EvalSymlinks(targetParent)
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"..", "../missing/child"} {
		t.Run(suffix, func(t *testing.T) {
			relative := "alias/" + suffix
			want := filepath.Join(physicalParent, "missing", "child")
			if suffix == ".." {
				want = physicalParent
			}
			for _, path := range []string{relative, root + string(filepath.Separator) + relative} {
				got, err := ResolvePath(root, path)
				if err != nil || got != want {
					t.Fatalf("ResolvePath(%q) = (%q, %v), want %q", path, got, err, want)
				}
			}
		})
	}
}
