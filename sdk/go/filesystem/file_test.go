package filesystem

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyToReadsTheWholeOpenedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	const content = "header\nbody\n"
	if err := os.WriteFile(path, []byte(content), PrivateFileMode); err != nil {
		t.Fatal(err)
	}
	file, err := At(path).Open(AnySize)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := io.ReadFull(file, make([]byte, len("header\n"))); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := file.CopyTo(t.Context(), &out); err != nil || out.String() != content {
		t.Fatalf("copy after reading the header = %q, %v", out.String(), err)
	}
	if sum, err := file.SHA256(t.Context()); err != nil || sum != sha256.Sum256([]byte(content)) {
		t.Fatalf("digest after copy = %x, %v", sum, err)
	}
	if body, err := io.ReadAll(file); err != nil || string(body) != "body\n" {
		t.Fatalf("body after copy = %q, %v", body, err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), PrivateFileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := file.SHA256(t.Context()); !errors.Is(err, ErrChanged) {
		t.Fatalf("digest after replacement = %v, want ErrChanged", err)
	}
}
