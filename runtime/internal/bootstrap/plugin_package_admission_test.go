package bootstrap

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/frame/runtime/distribution"
)

// The package standard has a client report and ignore a field it does not know
// and a Skill that is not valid.
func TestPackageReportsWhatFlameLeavesOutOfIt(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	files := testPackage(t, "newer-package", nil)
	files["skills/review/SKILL.md"] = "---\nname: review\ndescription: Review this workspace\n---\nInspect each change.\n"
	files["skills/unnamed/SKILL.md"] = "---\ndescription: No name\n---\nInspect each change.\n"
	files[testManifestPath] = strings.Replace(files[testManifestPath], "{", `{"publisherNote":"from a newer standard",`, 1)
	source := poMCPPackage(t, files)

	_, err := pluginpackage.BuildRelease(t.Context(), source, plugin.Target{}, io.Discard, delivery.Contract().HasUnaryQuery)
	if err == nil || !strings.Contains(err.Error(), "publisherNote") || !strings.Contains(err.Error(), "unnamed") {
		t.Fatalf("the author did not learn what Flame leaves out: %v", err)
	}

	receipt := r.must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: r.uploadPackage(foreignArchive(t, "newer-package", source, files))}, fixtureCommandKey("install-newer-package")).(*protocol.PluginInstallation)
	release := r.pluginInstallation(receipt.ID).Details
	if !slices.Equal(release.Omissions.Fields, []string{"publisherNote"}) {
		t.Fatalf("unreported fields: %+v", release.Omissions)
	}
	if left := release.Omissions.Skills; len(left) != 1 || left[0].Name != "unnamed" || left[0].Reason == "" {
		t.Fatalf("unreported Skills: %+v", left)
	}
	if len(release.Skills) != 1 || release.Skills[0].Name != "review" {
		t.Fatalf("the valid Skill is not offered: %+v", release.Skills)
	}
}

func TestPackageWithAWrongDeclarationIsRefusedAsAWhole(t *testing.T) {
	r := poMCPOpen(t, testRuntimeConfig(t))
	for _, test := range []struct {
		name        string
		declaration map[string]any
		entry       string
	}{
		{"missing contract", map[string]any{
			"backend":       fixtureBackend{Runtime: "native", Entry: fixturePluginEntry},
			"contributions": []any{map[string]any{"id": "reports", "contract": "io.github.tangerg.flame/contracts/absent.json"}},
		}, `contribution "reports"`},
		{"unknown member", map[string]any{
			"inputs": []any{map[string]any{"id": "region", "title": "Region", "key": "REGION", "requird": true}},
		}, "/inputs/0/requird"},
		{"unknown placement", map[string]any{
			"components": []any{map[string]any{"id": "panel", "title": "Panel", "scope": "client", "placement": "sidebar", "entry": "panel.js", "export": "Panel"}},
		}, "/components/0/placement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := testPackage(t, "wrong-declaration", test.declaration)
			source := poMCPPackage(t, files)
			result := r.invoke(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: r.uploadPackage(foreignArchive(t, "wrong-declaration", source, files))}, fixtureCommandKey("install-"+test.name))
			if !errors.Is(result.Failure, protocol.ErrPackageInvalid) || !strings.Contains(protocol.ProjectError(result.Failure).Problem().Message, test.entry) {
				t.Fatalf("the refusal does not name the entry: %v", result.Failure)
			}
		})
	}
	if installed := r.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation]); len(installed.Data) != 0 {
		t.Fatalf("a refused package was installed: %+v", installed.Data)
	}
}

// foreignArchive is the package as another tool than Flame's builds it.
func foreignArchive(t *testing.T, name, source string, files map[string]string) []byte {
	t.Helper()
	manifest := distribution.Manifest{Package: name, Version: "1.0.0", Units: []distribution.Unit{}}
	for file := range files {
		manifest.Artifacts = append(manifest.Artifacts, distribution.Artifact{Path: file})
	}
	var archive bytes.Buffer
	if _, err := distribution.Build(t.Context(), source, manifest, &archive); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}
