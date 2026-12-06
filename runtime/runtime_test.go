package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestFreshRuntimeSubscriptionObservesFirstSkill(t *testing.T) {
	for _, name := range []string{
		"FLAME_PROVIDER", "FLAME_MODEL", "FLAME_APIKEY", "FLAME_BASEURL",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("FLAME_PROVIDER", "anthropic")
	t.Setenv("FLAME_MODEL", "claude-opus-5")
	data := disttest.TempDirectory(t)
	rt, err := Open(t.Context(), Config{
		DataDirectory: data, UserHomePath: disttest.TempDirectory(t), DefaultWorkspacePath: disttest.TempDirectory(t),
		ConfigDirectories: []string{disttest.TempDirectory(t)},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	})
	deadline, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	ctx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)
	_, events, err := rt.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{
		Topics: []protocol.RuntimeTopic{protocol.TopicSkillsChanged, protocol.TopicSessionsChanged},
	}, protocol.SubscriptionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(data, "skills", "first", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("---\nname: first\ndescription: First skill\n---\nUse the first skill.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	detached := errors.New("first skill observed")
	for event, err := range events {
		if context.Cause(ctx) == detached {
			if !errors.Is(err, context.Canceled) || !errors.Is(err, detached) || errors.Is(err, protocol.ErrInternalError) {
				t.Fatalf("canceled subscription delivered %+v, %v", event, err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if event.Type == protocol.RuntimeSkillsChanged {
			cancel(detached)
		}
	}
	t.Fatal("subscription ended without its cancellation cause", context.Cause(ctx))
}

func TestRuntimeRestartDoesNotUndoAStoredProviderClear(t *testing.T) {
	t.Setenv("FLAME_PROVIDER", "")
	t.Setenv("FLAME_APIKEY", "")
	t.Setenv("FLAME_BASEURL", "")
	t.Setenv("ANTHROPIC_API_KEY", "")

	configDirectory := disttest.TempDirectory(t)
	if err := os.WriteFile(
		filepath.Join(configDirectory, "config.yaml"),
		[]byte("provider: anthropic\nmodel: claude-opus-5\napiKey: sk-file\nbaseUrl: https://config.example.test\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	config := Config{
		DataDirectory:        disttest.TempDirectory(t),
		DefaultWorkspacePath: disttest.TempDirectory(t),
		UserHomePath:         disttest.TempDirectory(t),
		ConfigDirectories:    []string{configDirectory},
	}

	runtime, err := Open(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
		Provider: "anthropic",
		APIKey:   &protocol.ProviderConfigChange{Type: protocol.ProviderConfigClear},
	}, protocol.CommandOptions{IdempotencyKey: "clear-provider-before-restart"}); err != nil {
		_ = runtime.Close()
		t.Fatal(err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	providers, err := reopened.ListProviders(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range providers.Data {
		if candidate.ID != "anthropic" {
			continue
		}
		if candidate.Credential != nil || candidate.Configured {
			t.Fatalf("restart re-enabled cleared provider = %+v", candidate)
		}
		if candidate.BaseURL == nil || *candidate.BaseURL != "https://config.example.test" {
			t.Fatalf("restart changed stored provider endpoint = %+v", candidate)
		}
		return
	}
	t.Fatal("anthropic provider missing after restart")
}

func TestRuntimeCanConfigureRequiredKeyProviderAfterStartup(t *testing.T) {
	t.Setenv("FLAME_PROVIDER", "")
	t.Setenv("FLAME_MODEL", "")
	t.Setenv("FLAME_APIKEY", "")
	t.Setenv("FLAME_BASEURL", "")
	t.Setenv("ANTHROPIC_API_KEY", "")

	configDirectory := disttest.TempDirectory(t)
	if err := os.WriteFile(
		filepath.Join(configDirectory, "config.yaml"),
		[]byte("provider: anthropic\nmodel: claude-opus-5\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	config := Config{
		DataDirectory:        disttest.TempDirectory(t),
		DefaultWorkspacePath: disttest.TempDirectory(t),
		UserHomePath:         disttest.TempDirectory(t),
		ConfigDirectories:    []string{configDirectory},
	}

	runtime, err := Open(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := runtime.ListProviders(t.Context(), protocol.CallOptions{})
	if err != nil {
		_ = runtime.Close()
		t.Fatal(err)
	}
	configured := providerByID(t, providers.Data, "anthropic")
	if configured.Configured || configured.Credential != nil {
		_ = runtime.Close()
		t.Fatalf("provider started configured without a credential = %+v", configured)
	}

	key := "sk-stored-after-startup"
	configured, err = runtime.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
		Provider: "anthropic",
		APIKey: &protocol.ProviderConfigChange{
			Type:  protocol.ProviderConfigSet,
			Value: &key,
		},
	}, protocol.CommandOptions{IdempotencyKey: "configure-provider-after-startup"})
	if err != nil {
		_ = runtime.Close()
		t.Fatal(err)
	}
	if !configured.Configured || configured.Credential == nil || configured.Credential.Source != protocol.ProviderKeySourceStored {
		_ = runtime.Close()
		t.Fatalf("provider update did not establish stored configuration = %+v", configured)
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FLAME_APIKEY", "test-environment-provider-key")
	const processEndpoint = "https://process-provider.example.test"
	t.Setenv("FLAME_BASEURL", processEndpoint)
	reopened, err := Open(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	providers, err = reopened.ListProviders(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	configured = providerByID(t, providers.Data, "anthropic")
	if !configured.Configured || configured.Credential == nil || configured.Credential.Source != protocol.ProviderKeySourceStored {
		t.Fatalf("stored provider configuration did not survive restart = %+v", configured)
	}

	configured, err = reopened.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
		Provider: "anthropic", APIKey: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigClear},
	}, protocol.CommandOptions{IdempotencyKey: "clear-stored-provider-key"})
	if err != nil {
		t.Fatal(err)
	}
	if configured.Credential != nil {
		t.Fatalf("clearing the stored key exposed a credential for another endpoint: %+v", configured)
	}
	configured, err = reopened.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
		Provider: "anthropic", BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new(processEndpoint)},
	}, protocol.CommandOptions{IdempotencyKey: "use-environment-provider-endpoint"})
	if err != nil {
		t.Fatal(err)
	}
	if configured.Credential == nil || configured.Credential.Source != protocol.ProviderKeySourceEnv {
		t.Fatalf("the process endpoint did not receive its environment credential: %+v", configured)
	}
}

func TestRuntimeKeepsStartupProviderSettingsWithTheirSource(t *testing.T) {
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_APIKEY", "test-process-key")
	t.Setenv("FLAME_BASEURL", "")
	configDirectory := disttest.TempDirectory(t)
	const endpoint = "https://file-provider.example.test"
	const utilityModel = "claude-haiku-4-5"
	contents := "provider: anthropic\nmodel: claude-opus-5\napiKey: test-file-key\nbaseUrl: " + endpoint + "\nutilityModel: " + utilityModel + "\n"
	if err := os.WriteFile(filepath.Join(configDirectory, "config.yaml"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	rt, err := Open(t.Context(), Config{
		DataDirectory: disttest.TempDirectory(t), DefaultWorkspacePath: disttest.TempDirectory(t),
		UserHomePath: disttest.TempDirectory(t), ConfigDirectories: []string{configDirectory},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	})
	providers, err := rt.ListProviders(t.Context(), protocol.CallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	file := providerByID(t, providers.Data, "anthropic")
	if file.BaseURL == nil || *file.BaseURL != endpoint || file.Credential == nil || file.Credential.Source != protocol.ProviderKeySourceStored {
		t.Errorf("file provider lost its saved connection: %+v", file)
	}
	process := providerByID(t, providers.Data, "deepseek")
	if process.BaseURL != nil || process.Credential == nil || process.Credential.Source != protocol.ProviderKeySourceEnv {
		t.Errorf("process provider received file configuration: %+v", process)
	}
	role, err := rt.GetUtilityRole(t.Context(), protocol.CallOptions{})
	if err != nil || role.Provider != "anthropic" || role.Model != utilityModel {
		t.Errorf("file utility model lost its provider: %+v, %v", role, err)
	}
}

func providerByID(t *testing.T, providers []protocol.Provider, id string) *protocol.Provider {
	t.Helper()
	for index := range providers {
		if providers[index].ID == id {
			return &providers[index]
		}
	}
	t.Fatalf("provider %q is missing", id)
	return nil
}
