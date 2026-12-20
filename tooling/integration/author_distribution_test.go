//go:build author

package integration

import (
	"bytes"
	"crypto/rand"
	json "encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/tooling/internal/firstparty"

	flameruntime "github.com/Tangerg/flame/runtime"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

// standaloneAuthor is a first-party plugin re-exported as an independent
// author project and driven through one private command.
type standaloneAuthor struct {
	name string
	// typescript authors package with npm under the manifest's release name;
	// Go authors relocate their module and build with the Go kit.
	typescript bool
	// contribution carries the author's contract and receives the command.
	contribution string
	// publishedContract, when set, is the host contract the author must keep.
	publishedContract string
	method, input     string
	// memoryProvider authors become the selected Memory provider.
	memoryProvider bool
}

var standaloneAuthors = []standaloneAuthor{
	{
		name: "guardrails", contribution: "guardrails-policy",
		method: firstparty.GuardrailsReplacePolicyV1Method, input: `{"expectedRevision":1,"phrases":["private phrase"]}`,
	},
	{
		name: "memory", contribution: "memory-provider", publishedContract: memorycontract.CapabilityJSON,
		method: memorycontract.AddV3Method, input: `{"scope":"user","cwd":"","content":"independent author fact"}`,
		memoryProvider: true,
	},
	{
		name: "usagereports", typescript: true, contribution: "usage-reports", publishedContract: firstparty.UsageReportsCapabilityJSON,
		method: firstparty.UsageReportsCaptureV1Method, input: `{"period":"daily"}`,
	},
}

func TestStandalonePluginArchiveRetainsItsContractAndPrivateCommandOwner(t *testing.T) {
	for _, author := range standaloneAuthors {
		t.Run(author.name, func(t *testing.T) {
			verifyStandalonePlugin(t, author)
		})
	}
}

func verifyStandalonePlugin(t *testing.T, author standaloneAuthor) {
	name := author.name
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	t.Setenv("FLAME_A2A_AGENTS", "")
	t.Setenv("FLAME_A2A_RPC_ORIGINS", "")
	root := t.TempDir()
	project := filepath.Join(root, "author project 作者")
	_, file, _, _ := runtime.Caller(0)
	repository := filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	execute := func(directory string, env []string, command string, args ...string) {
		t.Helper()
		process := exec.CommandContext(t.Context(), command, args...)
		process.Dir, process.Env = directory, env
		if output, err := process.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", command, args, err, output)
		}
	}
	export := []string{"tooling/plugins/build-author-kit.mjs", "--plugin", name, "--output", project, "--offline"}
	if !author.typescript {
		export = append(export, "--module-path", "example.com/flame-author/"+name)
	}
	execute(repository, os.Environ(), "node", export...)
	env := append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off", "GOFLAGS=-mod=vendor", "GOMODCACHE="+filepath.Join(root, "module-cache"))
	output, archives := filepath.Join(root, "package"), filepath.Join(root, "archives")
	if author.typescript {
		execute(project, env, "npm", "run", "package", "--", "--output", output, "--archives", archives)
	} else {
		execute(project, env, "node", "build.mjs", "--source", project, "--os", runtime.GOOS, "--arch", runtime.GOARCH, "--output", output, "--archives", archives)
	}
	files, err := filepath.Glob(filepath.Join(archives, "*.zip"))
	if err != nil || len(files) != 1 {
		t.Fatalf("release archive = %v, %v", files, err)
	}
	if author.typescript {
		manifest, err := os.ReadFile(filepath.Join(repository, "plugins", name, "package", "plugin.json"))
		if err != nil {
			t.Fatal(err)
		}
		var identity struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(manifest, &identity); err != nil {
			t.Fatal(err)
		}
		if filepath.Base(files[0]) != "plugin-"+identity.Name+"-"+identity.Version+".zip" {
			t.Fatal("portable author artifact differs from its manifest identity")
		}
	}
	cfg := flameruntime.Config{DataDirectory: disttest.TempDirectory(t), UserHomePath: disttest.TempDirectory(t), ConfigDirectories: []string{disttest.TempDirectory(t)}}
	host, err := flameruntime.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	description, err := host.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	uploaded, err := host.StageContent(t.Context(), protocol.Upload{Key: rand.Text(), Scope: description.Scope, Purpose: "package", MediaType: "application/zip", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := host.InstallPlugin(t.Context(), protocol.InstallPluginRequest{Source: protocol.PackageSource{Kind: protocol.PackageUpload, Ref: uploaded.Value.Ref, SHA256: uploaded.Value.SHA256}}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetPluginEnablement(t.Context(), protocol.SetPluginEnablementRequest{ReleaseID: protocol.ReleaseID{InstallationID: receipt.ID, Release: receipt.Selected.Digest}, Version: receipt.Version, Enabled: true}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	page, err := host.ListPlugins(t.Context(), protocol.ListPluginsRequest{InstallationID: receipt.ID})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(page.Data, func(value protocol.PluginInstallation) bool {
		return value.ID == receipt.ID
	})
	if index < 0 || page.Data[index].Selected.Digest != receipt.Selected.Digest {
		t.Fatal("independent author did not retain its installed release")
	}
	installed := page.Data[index]
	release, err := host.GetPluginRelease(t.Context(), protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest})
	if err != nil {
		t.Fatal(err)
	}
	var source protocol.Source
	for _, contribution := range release.Contributions {
		if contribution.ID == author.contribution {
			source = contribution.Source
		}
	}
	if source.ContractDigest == "" {
		t.Fatal("author did not publish its own contract")
	}
	if author.publishedContract != "" {
		published, err := plugincontract.ParseCapability([]byte(author.publishedContract))
		if err != nil {
			t.Fatal(err)
		}
		if source.ContractDigest != published.Identity().Digest().String() || source.Contract != published.Config().Reference {
			t.Fatal("standalone author changed the contract its host publishes")
		}
	}
	request := protocol.CallPluginRequest{
		InvocationTarget: protocol.InvocationTarget{Source: source, Operation: author.method,
			Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: []byte(author.input),
	}
	if author.memoryProvider {
		if len(release.Components) == 0 {
			t.Fatal("author release lost its component")
		}
		roles, err := host.ListRoles(t.Context(), protocol.ListRolesRequest{Role: "memory"})
		if err != nil || len(roles.Data) != 1 {
			t.Fatalf("memory role unavailable: %v", err)
		}
		selected, err := host.ChooseRole(t.Context(), protocol.ChooseRoleRequest{Role: "memory", Version: roles.Data[0].Version, Selected: &source}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
		if err != nil || selected.Selected == nil || *selected.Selected != source {
			t.Fatalf("select independent Memory: %+v, %v", selected, err)
		}
	}
	options := protocol.CommandOptions{IdempotencyKey: "fixture-command-standalone-command"}
	original, err := host.CallPlugin(t.Context(), request, options)
	if err != nil {
		t.Fatalf("author command = %+v, %v", original, err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	host, err = flameruntime.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	lookup, err := host.GetCommand(t.Context(), protocol.GetCommandRequest{Key: options.IdempotencyKey})
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := lookup.PluginOutput(description.Scope, "plugins.call", options.IdempotencyKey, request.InvocationTarget)
	if err != nil || !bytes.Equal(recovered.Output, original.Output) {
		t.Fatalf("original command changed after restart: %+v, %v", recovered, err)
	}
	if author.memoryProvider {
		providers, err := host.ListRoles(t.Context(), protocol.ListRolesRequest{Role: "memory"})
		if err != nil {
			t.Fatal(err)
		}
		selected := false
		for _, provider := range providers.Data {
			if provider.Role == "memory" {
				selected = provider.Selected != nil && *provider.Selected == source
			}
		}
		if !selected {
			t.Fatal("restart replaced the selected independent provider")
		}
		request.Operation = memorycontract.ListV3Method
		request.Input = []byte(`{"scope":"user","cwd":"","cursor":""}`)
		reply, err := host.CallPlugin(t.Context(), request, protocol.CommandOptions{})
		if err != nil {
			t.Fatalf("read independent Memory: %+v, %v", reply, err)
		}
		var page memorycontract.ListV3Output
		if err := json.Unmarshal([]byte(reply.Output), &page, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(err)
		}
		if len(page.Rows) != 1 || page.Rows[0] == nil || page.Rows[0].Content != "independent author fact" {
			t.Fatalf("recovery changed the private business result: %+v", page)
		}
		var added memorycontract.AddV3Output
		if err := json.Unmarshal([]byte(original.Output), &added, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(err)
		}
		if added.Item == nil || string(page.Rows[0].Id) != string(added.Item.Id) {
			t.Fatal("original command created another item")
		}
	}
}
