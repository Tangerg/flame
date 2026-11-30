package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/frame/distribution"
	"github.com/Tangerg/frame/value"
)

const archiveTestCA = "FLAME_TEST_PLUGIN_ARCHIVE_CA"

func TestPluginArchiveAcquisition(t *testing.T) {
	binary := buildTestBinary(t)
	local := t.TempDir()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), []byte(`{"name":"external.review","version":"1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if _, err := distribution.Build(t.Context(), source, distribution.Manifest{
		Package: "external.review", Version: "1.0.0",
		Artifacts: []distribution.Artifact{{Path: "plugin.json"}},
	}, &archive); err != nil {
		t.Fatal(err)
	}
	asset := http.NewServeMux()
	asset.HandleFunc("GET /release", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/review.zip", http.StatusFound)
	})
	asset.HandleFunc("GET /review.zip", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive.Bytes())
	})
	server := httptest.NewTLSServer(asset)
	t.Cleanup(server.Close)
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	environment := terminalTestEnvironment(t, map[string]string{archiveTestCA: string(certificate)})
	invoke := func(checksum, output string) ([]byte, error) {
		t.Helper()
		command := exec.CommandContext(t.Context(), binary, "-test.run=^TestPluginArchiveProcess$", "--",
			"--runtime-mode", "remote", "--runtime-url", "http://127.0.0.1:1",
			"plugins", "acquire", server.URL+"/release", "--sha256", checksum, "--output", output)
		command.Env = environment
		return command.CombinedOutput()
	}
	checksum := value.Hash(archive.Bytes()).String()
	destination := filepath.Join(local, "review.zip")
	if output, err := invoke(value.Hash([]byte("another archive")).String(), destination); err == nil ||
		!strings.Contains(string(output), "sha256 does not match") {
		t.Fatalf("download with the wrong checksum: %v\n%s", err, output)
	}
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a mismatched download published a file: %v", err)
	}
	if output, err := invoke(checksum, destination); err != nil || strings.TrimSpace(string(output)) != destination {
		t.Fatalf("download with the pinned checksum: %v\n%s", err, output)
	}
	if received, err := os.ReadFile(destination); err != nil || !bytes.Equal(received, archive.Bytes()) {
		t.Fatalf("published archive differs from the selected release bytes: %v", err)
	}
	occupied := filepath.Join(local, "occupied.zip")
	if err := os.WriteFile(occupied, []byte("keep original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := invoke(checksum, occupied); err == nil {
		t.Fatalf("download replaced an occupied path: %s", output)
	}
	if original, err := os.ReadFile(occupied); err != nil || string(original) != "keep original" {
		t.Fatalf("the existing file changed: %q, %v", original, err)
	}
	if entries, err := os.ReadDir(local); err != nil || len(entries) != 2 {
		t.Fatalf("archive publication left unexpected files: %v, %v", entries, err)
	}
}

func TestPluginArchiveProcess(t *testing.T) {
	certificate := os.Getenv(archiveTestCA)
	if certificate == "" {
		return
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(certificate)) {
		t.Fatal("invalid test certificate")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	http.DefaultTransport = transport
	os.Args = append([]string{os.Args[0]}, flag.Args()...)
	main()
}
