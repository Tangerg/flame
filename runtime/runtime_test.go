package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func isolatedConfig(t *testing.T) Config {
	t.Helper()
	testsupport.IsolateProviderEnvironment(t)
	return Config{
		DataDirectory:        disttest.TempDirectory(t),
		DefaultWorkspacePath: disttest.TempDirectory(t),
		UserHomePath:         disttest.TempDirectory(t),
		ConfigDirectories:    []string{disttest.TempDirectory(t)},
	}
}

func openTestRuntime(t *testing.T, config Config) *Runtime {
	t.Helper()
	rt, err := Open(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	})
	return rt
}

func restartRuntime(t *testing.T, rt *Runtime, config Config) *Runtime {
	t.Helper()
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	return openTestRuntime(t, config)
}

func TestNativeCancellation(t *testing.T) {
	config := isolatedConfig(t)
	rt := openTestRuntime(t, config)
	t.Run("before dispatch", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		stopped := errors.New("caller canceled before dispatch")
		cancel(stopped)

		if _, err := rt.Discover(ctx); !errors.Is(err, context.Canceled) || !errors.Is(err, stopped) || errors.Is(err, protocol.ErrInternal) {
			t.Fatalf("native request lost its cancellation category or cause: %v", err)
		}
	})
	t.Run("detach after the first skill event", func(t *testing.T) {
		deadline, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		ctx, cancel := context.WithCancelCause(deadline)
		defer cancel(nil)
		_, events, err := rt.WatchRuntime(ctx, protocol.WatchRuntimeRequest{
			Topics: []protocol.Topic{{Name: protocol.TopicSkills}, {Name: protocol.TopicSessions}},
		})
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(config.DataDirectory, "skills", "first", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("---\nname: first\ndescription: First skill\n---\nUse the first skill.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		detached := errors.New("first skill observed")
		for event, err := range events {
			if context.Cause(ctx) == detached {
				if !errors.Is(err, context.Canceled) || !errors.Is(err, detached) || errors.Is(err, protocol.ErrInternal) {
					t.Fatalf("canceled subscription delivered %+v, %v", event, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if event.Invalidate != nil && event.Invalidate.Topic.Name == protocol.TopicSkills {
				cancel(detached)
			}
		}
		t.Fatal("subscription ended without its cancellation cause", context.Cause(ctx))
	})
	t.Run("read a canceled subscription after shutdown", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		_, events, err := rt.WatchRuntime(ctx, protocol.WatchRuntimeRequest{
			Topics: []protocol.Topic{{Name: protocol.TopicSessions}},
		})
		if err != nil {
			t.Fatal(err)
		}
		detached := errors.New("observer detached")
		cancel(detached)
		if err := rt.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := rt.Discover(t.Context()); !errors.Is(err, ErrClosed) {
			t.Fatalf("native request after closing the Runtime: %v", err)
		}
		var observationErr error
		for event, err := range events {
			if err == nil {
				t.Fatalf("canceled subscription delivered %+v", event)
			}
			observationErr = err
		}
		if !errors.Is(observationErr, context.Canceled) || !errors.Is(observationErr, detached) || errors.Is(observationErr, protocol.ErrInternal) {
			t.Fatalf("canceled subscription returned %v", observationErr)
		}
	})
}

func TestLaunchConfigurationAppliesUntilAPersonDecides(t *testing.T) {
	config := isolatedConfig(t)
	t.Setenv("FLAME_PROVIDER", "deepseek")
	t.Setenv("FLAME_MODEL", "deepseek-chat")
	t.Setenv("FLAME_APIKEY", "test-process-key")
	t.Setenv("FLAME_BASEURL", "")
	configure := func(endpoint, utilityModel string) {
		t.Helper()
		contents := "provider: anthropic\nmodel: claude-opus-5\napiKey: test-file-key\nbaseUrl: " + endpoint + "\nutilityModel: " + utilityModel + "\n"
		if err := os.WriteFile(filepath.Join(config.ConfigDirectories[0], "config.yaml"), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connection := func(rt *Runtime, id, endpoint string, source protocol.ProviderConnectionSource) *protocol.Provider {
		t.Helper()
		page, err := rt.ListProviders(t.Context(), protocol.ListProvidersRequest{})
		if err != nil {
			t.Fatal(err)
		}
		entry := providerByID(t, page.Data, id)
		var current string
		if entry.BaseURL != nil {
			current = *entry.BaseURL
		}
		if current != endpoint || entry.ConnectionSource != source || !entry.Configured || !entry.Credential.Configured {
			t.Fatalf("connection of %s = %+v, want the %s one to %q", id, entry, source, endpoint)
		}
		return entry
	}
	utilityModel := func(rt *Runtime, want *protocol.SessionModel) *protocol.RoleModel {
		t.Helper()
		role, err := rt.GetModelRole(t.Context(), protocol.GetModelRoleRequest{Role: protocol.RoleUtility})
		if err != nil || !reflect.DeepEqual(role.Model, want) {
			t.Fatalf("utility model = %+v, %v, want %+v", role, err, want)
		}
		return role
	}
	const first, second, saved = "https://first.example.test", "https://second.example.test", "https://saved.example.test"

	configure(first, "claude-haiku-4-5")
	rt := openTestRuntime(t, config)
	connection(rt, "anthropic", first, protocol.ProviderConnectionLaunch)
	connection(rt, "deepseek", "", protocol.ProviderConnectionLaunch)
	utilityModel(rt, &protocol.SessionModel{Provider: "anthropic", Model: "claude-haiku-4-5"})

	configure(second, "claude-opus-5")
	rt = restartRuntime(t, rt, config)
	launched := connection(rt, "anthropic", second, protocol.ProviderConnectionLaunch)
	role := utilityModel(rt, &protocol.SessionModel{Provider: "anthropic", Model: "claude-opus-5"})

	if _, err := rt.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{Provider: "anthropic", Version: launched.Version,
		BaseURL: protocol.Set(saved), Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-saved-key")},
	}, protocol.CommandOptions{IdempotencyKey: "save-a-provider-connection"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SetModelRole(t.Context(), protocol.RoleModel{Role: protocol.RoleUtility, Version: role.Version}, protocol.CommandOptions{IdempotencyKey: "choose-no-utility-model"}); err != nil {
		t.Fatal(err)
	}
	rt = restartRuntime(t, rt, config)
	edited := connection(rt, "anthropic", saved, protocol.ProviderConnectionSaved)
	utilityModel(rt, nil)

	if _, err := rt.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{Provider: "anthropic", Version: edited.Version,
		BaseURL: protocol.Clear[string](), Credential: &protocol.SecretEdit{Op: protocol.SecretClear},
	}, protocol.CommandOptions{IdempotencyKey: "remove-the-saved-connection"}); err != nil {
		t.Fatal(err)
	}
	connection(rt, "anthropic", second, protocol.ProviderConnectionLaunch)
}

func TestRuntimeCanConfigureRequiredKeyProviderAfterStartup(t *testing.T) {
	config := isolatedConfig(t)
	t.Setenv("FLAME_PROVIDER", "")
	t.Setenv("FLAME_MODEL", "")
	if err := os.WriteFile(filepath.Join(config.ConfigDirectories[0], "config.yaml"), []byte("provider: anthropic\nmodel: claude-opus-5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime := openTestRuntime(t, config)
	providers, err := runtime.ListProviders(t.Context(), protocol.ListProvidersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	configured := providerByID(t, providers.Data, "anthropic")
	if configured.Configured || configured.Credential.Configured {
		t.Fatalf("provider started configured without a credential = %+v", configured)
	}

	key := "sk-stored-after-startup"
	configured, err = runtime.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{Version: configured.Version,
		Provider: "anthropic",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet,
			Value: &key,
		},
	}, protocol.CommandOptions{IdempotencyKey: "configure-provider-after-startup"})
	if err != nil {
		t.Fatal(err)
	}
	if !configured.Configured || !configured.Credential.Configured || configured.ConnectionSource != protocol.ProviderConnectionSaved {
		t.Fatalf("provider update did not establish stored configuration = %+v", configured)
	}
	t.Setenv("FLAME_APIKEY", "test-environment-provider-key")
	const processEndpoint = "https://process-provider.example.test"
	t.Setenv("FLAME_BASEURL", processEndpoint)
	reopened := restartRuntime(t, runtime, config)
	providers, err = reopened.ListProviders(t.Context(), protocol.ListProvidersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	configured = providerByID(t, providers.Data, "anthropic")
	if !configured.Configured || !configured.Credential.Configured || configured.ConnectionSource != protocol.ProviderConnectionSaved {
		t.Fatalf("stored provider configuration did not survive restart = %+v", configured)
	}

	configured, err = reopened.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{Version: configured.Version,
		Provider: "anthropic", Credential: &protocol.SecretEdit{Op: protocol.SecretClear},
	}, protocol.CommandOptions{IdempotencyKey: "clear-stored-provider-key"})
	if err != nil {
		t.Fatal(err)
	}
	if !configured.Credential.Configured || configured.BaseURL == nil || *configured.BaseURL != processEndpoint || configured.ConnectionSource != protocol.ProviderConnectionLaunch {
		t.Fatalf("the environment's connection did not take over from the saved key: %+v", configured)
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

func TestNativeStreamCapacityReturnsOnDetach(t *testing.T) {
	rt := openTestRuntime(t, isolatedConfig(t))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	info, err := rt.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicSessions}}}
	_, first, err := rt.WatchRuntime(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	for range info.Limits.MaxStreams - 1 {
		if _, _, err := rt.WatchRuntime(ctx, request); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := rt.WatchRuntime(ctx, request); !errors.Is(err, protocol.ErrRateLimited) {
		t.Fatalf("admitted more streams than advertised: %v", err)
	}
	if _, err := rt.CreateSession(ctx, protocol.CreateSessionRequest{}, protocol.CommandOptions{IdempotencyKey: rand.Text()}); err != nil {
		t.Fatal(err)
	}
	for _, err := range first {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if _, _, err := rt.WatchRuntime(ctx, request); err != nil {
		t.Fatalf("detached stream still consumes capacity: %v", err)
	}
}
