package bootstrap

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framebrowser "github.com/Tangerg/frame/runtime/browser"
)

// Stop before admission: the browser reads the exact prepared bytes but
// never runs code or takes ownership of an exit proof.
func (r *poMCPRuntime) requireComponentModule(asset protocol.PluginAssetRequest) {
	t := r.t
	t.Helper()
	client := connectRuntimeHTTP(t, r.Instance, r.api, 4<<20)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	command := func() protocol.CommandOptions { return protocol.CommandOptions{IdempotencyKey: rand.Text()} }
	opening := protocol.OpenRealmRequest{ResumeToken: rand.Text() + rand.Text()}
	key := command()
	opened, err := client.OpenRealm(ctx, opening, key)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := client.OpenRealm(ctx, opening, key)
	if err != nil || replay.Realm.ID != opened.Realm.ID || replay.Credential != opened.Credential {
		t.Fatalf("lost original Realm: %v", err)
	}
	lookup, err := client.GetCommand(ctx, protocol.GetCommandRequest{Key: key.IdempotencyKey})
	if err != nil || lookup.Body == nil || lookup.Body.State != "redacted" || lookup.Decision != nil || len(lookup.Body.Refs) != 1 || lookup.Body.Refs[0].ID != string(opened.Realm.ID) {
		t.Fatalf("ordinary lookup of a browser credential: %+v, %v", lookup, err)
	}
	control, err := client.BrowserContext(ctx, opened.Credential, "")
	if err != nil {
		t.Fatal(err)
	}
	item := r.pluginInstallation(asset.InstallationID)
	target := protocol.ComponentContext{}
	for _, entry := range item.Details.Components {
		if entry.ID == asset.ComponentID {
			target.Scope = entry.Scope
		}
	}
	switch target.Scope {
	case extension.ComponentScopeInstallation:
		target.InstallationID = asset.InstallationID
	case extension.ComponentScopeClient:
		target.ClientID = rand.Text()
	default:
		t.Fatalf("unexpected module scope %s", target.Scope)
	}
	request := protocol.AcquireComponentRequest{ReleaseID: asset.ReleaseID, RealmID: opened.Realm.ID, ComponentID: asset.ComponentID, Context: target, Command: protocol.PluginBrowserCommandID{Turn: 1}}
	if _, err := client.AcquireComponent(ctx, request, command()); !errors.Is(err, protocol.ErrRealmInvalid) {
		t.Fatalf("acquired without original credential: %v", err)
	}
	if _, err := client.ReadPluginAsset(ctx, asset); !errors.Is(err, protocol.ErrAssetForbidden) {
		t.Fatalf("read module without a plan or use: %v", err)
	}
	result := make(chan error, 1)
	acquire, stop := context.WithCancel(control)
	defer stop()
	go func() { _, err := client.AcquireComponent(acquire, request, command()); result <- err }()
	var poll framebrowser.Poll
	for len(poll.Plans) == 0 {
		select {
		case err := <-result:
			t.Fatalf("component returned before preparation: %v", err)
		default:
		}
		input := generatedJSON(t, map[string]any{"protocol": opened.Realm.Protocol, "method": "poll", "input": framebrowser.PollRequest{After: poll.Revision}})
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, opened.Realm.ControlEndpoint, strings.NewReader(input.String()))
		req.Header.Set("Authorization", "Bearer "+opened.Credential)
		out := httptest.NewRecorder()
		r.PluginControl().ServeHTTP(out, req)
		if out.Code != http.StatusOK {
			t.Fatalf("poll: %d %s", out.Code, out.Body)
		}
		if err := json.Unmarshal(out.Body.Bytes(), &poll); err != nil {
			t.Fatal(err)
		}
	}
	plan := poll.Plans[0]
	loader, err := client.BrowserContext(ctx, opened.Credential, "plan."+plan.ExecutionID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := client.ReadPluginAsset(loader, asset)
	if err != nil || content.Purpose != "module" || content.SHA256 != plan.Unit.Module.Digest.String() {
		t.Fatalf("module metadata: %+v, %v", content, err)
	}
	bytes, err := client.ReadContent(loader, content.Ref)
	if err != nil || len(bytes) == 0 || protocol.ContentDigest(bytes) != content.SHA256 {
		t.Fatalf("prepared module bytes: %d, %v", len(bytes), err)
	}
	if _, err := client.ReadContent(ctx, content.Ref); err == nil {
		t.Fatal("unprivileged read used the loader's reference")
	}
	stop()
	if err := <-result; err == nil {
		t.Fatal("unadmitted module granted a use")
	}
	seal := command()
	closed, err := client.SealRealm(control, protocol.SealRealmRequest{RealmID: opened.Realm.ID}, seal)
	if err != nil || !closed.Sealed {
		t.Fatalf("seal: %+v, %v", closed, err)
	}
	again, err := client.SealRealm(control, protocol.SealRealmRequest{RealmID: opened.Realm.ID}, seal)
	if err != nil || *again != *closed {
		t.Fatalf("seal replay changed the original result: %+v, %v", again, err)
	}
	if _, err := client.ReadContent(loader, content.Ref); err == nil {
		t.Fatal("sealed Realm could still read an issued module reference")
	}
}
