package bootstrap

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	json "encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type planAccounts struct {
	Active        string `json:"active"`
	Pending       bool   `json:"pending"`
	Reference     string `json:"reference"`
	Registrations []struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"registrations"`
}

func TestCodingPlanChatGPTSignIn(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	var authorization atomic.Pointer[url.URL]
	var exchanges, refreshes, revocations, calls atomic.Int32
	const clientID = "issued-flame-client"
	const issuer = "https://auth.openai.com"
	const resource = "https://api.openai.com/v1"
	const scopes = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if req.UserAgent() != "Flame" {
			t.Errorf("missing Flame identity on %s", req.Host)
		}
		if req.Host == "auth.openai.com" && req.Header.Get("Authorization") != "" {
			t.Error("unexpected credentials on authorization host")
		}
		if req.Host == "api.openai.com" && req.Header.Get("Authorization") != "Bearer fresh-access" {
			t.Error("wrong model authorization")
		}
		switch req.Method + " " + req.Host + req.URL.RequestURI() {
		case "GET auth.openai.com/.well-known/openid-configuration":
			fmt.Fprint(w, `{"issuer":"https://auth.openai.com","jwks_uri":"https://auth.openai.com/test/keys","revocation_endpoint":"https://auth.openai.com/test/revoke"}`)
		case "GET auth.openai.com/test/keys":
			fmt.Fprintf(w, `{"keys":[{"kid":"one","kty":"RSA","use":"sig","alg":"RS256","n":%q,"e":"AQAB"}]}`, encode(key.PublicKey.N.Bytes()))
		case "POST auth.openai.com/api/accounts/oauth/token":
			if req.ParseForm() != nil || req.PostForm.Get("resource") != resource || req.PostForm.Get("client_id") != clientID || req.PostForm.Has("client_secret") {
				t.Error("wrong resource or client binding")
			}
			switch req.PostForm.Get("grant_type") {
			case "authorization_code":
				exchanges.Add(1)
				q := authorization.Load().Query()
				challenge := sha256.Sum256([]byte(req.PostForm.Get("code_verifier")))
				if encode(challenge[:]) != q.Get("code_challenge") || req.PostForm.Get("redirect_uri") != q.Get("redirect_uri") {
					t.Error("PKCE or callback changed")
				}
				nonce, sub, aud, scope := q.Get("nonce"), "person", clientID, scopes
				code := req.PostForm.Get("code")
				switch code {
				case "wrong-nonce":
					nonce = "not-the-nonce"
				case "wrong-account":
					sub = "other-person"
				case "wrong-audience":
					aud = "another-client"
				case "no-plan":
					scope = "openid profile email"
				}
				claims := fmt.Sprintf(`{"iss":%q,"aud":%q,"sub":%q,"exp":%d,"nonce":%q,"email":"person@example.org"}`, issuer, aud, sub, time.Now().Add(time.Hour).Unix(), nonce)
				signed := encode([]byte(`{"alg":"RS256","kid":"one"}`)) + "." + encode([]byte(claims))
				hash := sha256.Sum256([]byte(signed))
				sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
				if err != nil {
					t.Error(err)
					return
				}
				if code == "wrong-signature" {
					sig[0] ^= 1
				}
				fmt.Fprintf(w, `{"access_token":"near-expiry","refresh_token":"first-refresh","token_type":"Bearer","expires_in":5,"scope":%q,"id_token":%q}`, scope, signed+"."+encode(sig))
			case "refresh_token":
				if refreshes.Add(1) == 3 {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"error":"invalid_grant"}`)
					return
				}
				if req.PostForm.Get("refresh_token") != "first-refresh" || req.PostForm.Has("scope") {
					t.Error("incorrect refresh request")
				}
				fmt.Fprint(w, `{"access_token":"fresh-access","refresh_token":"rotated-refresh","token_type":"Bearer","expires_in":3600}`)
			default:
				t.Error("unexpected OAuth grant")
			}
		case "POST auth.openai.com/test/revoke":
			n := revocations.Add(1)
			if req.ParseForm() != nil || req.PostForm.Get("client_id") != clientID || req.PostForm.Get("token_type_hint") != "refresh_token" || req.PostForm.Get("token") != "rotated-refresh" {
				t.Error("did not revoke the rotated token")
			}
			if n > 1 {
				w.WriteHeader(http.StatusForbidden)
			}
		case "GET api.openai.com/v1/models":
			fmt.Fprint(w, `{"models":[{"slug":"subscriber-model","display_name":"Subscriber","visibility":"list"},{"slug":"hidden-model","visibility":"hide"}],"data":[{"id":"metered-model"}]}`)
		case "POST api.openai.com/v1/responses":
			serveChatGPTResponse(t, w, req, calls.Add(1))
		default:
			t.Errorf("unexpected request %s %s%s", req.Method, req.Host, req.URL.Path)
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("chatgpt", "subscriber-model")
	cfg.approvalMode = approval.ModeYolo

	r := poMCPOpen(t, cfg)
	source := codingPlanPackage(t, upstream.Listener.Addr().String())
	installed := activateProviderPackage(r, source)
	request := installedCapabilityRequests(t, installed, "account")
	status := func() *planAccounts {
		payload := r.mustPluginCall(request("flame.coding-plan/accounts.v1", struct{}{}), "")
		for _, secret := range []string{"near-expiry", "fresh-access", "first-refresh", "rotated-refresh", clientID} {
			if strings.Contains(payload, secret) {
				t.Fatal("credential material escaped to account settings")
			}
		}
		var state planAccounts
		if err := json.Unmarshal([]byte(payload), &state); err != nil {
			t.Fatal(err)
		}
		return &state
	}
	hostID := ""
	begin := func(saved string) url.Values {
		t.Helper()
		link := pluginOutput[struct {
			URL string `json:"url"`
		}](r, request("flame.coding-plan/authorize.v1", map[string]string{"registration": saved}), "")
		auth, err := url.Parse(link.URL)
		if err != nil || auth.Scheme != "https" || auth.Host != "auth.openai.com" || auth.Path != "/api/accounts/authorize" {
			t.Fatal("invalid authorization endpoint")
		}
		q := auth.Query()
		if q.Get("resource") != resource || q.Get("scope") != scopes || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || !strings.HasPrefix(q.Get("ext_agent_host_id"), "urn:uuid:") {
			t.Fatal("incomplete authorization")
		}
		if saved == "" && (q.Get("client_id") != "dynamic_agent_client" || q.Get("agent_name_hint") != "Flame") || saved != "" && (q.Get("client_id") != clientID || q.Has("agent_name_hint")) {
			t.Fatal("wrong registration mode")
		}
		if hostID == "" {
			hostID = q.Get("ext_agent_host_id")
		}
		if q.Get("ext_agent_host_id") != hostID {
			t.Fatal("host ID changed")
		}
		if old := authorization.Swap(auth); old != nil && (old.Query().Get("state") == q.Get("state") || old.Query().Get("nonce") == q.Get("nonce") || old.Query().Get("code_challenge") == q.Get("code_challenge")) {
			t.Fatal("reused authorization challenge")
		}
		return q
	}
	callback := func(q url.Values, params url.Values, want int) {
		t.Helper()
		target, err := url.Parse(q.Get("redirect_uri"))
		if err != nil || target.Scheme != "http" || target.Hostname() != "127.0.0.1" || target.Port() == "" || target.Path != "/auth/callback" {
			t.Fatal("invalid callback")
		}
		if !params.Has("state") {
			params.Set("state", q.Get("state"))
		}
		target.RawQuery = params.Encode()
		client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Get(target.String())
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("sign-in callback status %d, want %d", res.StatusCode, want)
		}
	}
	q := begin("")
	callback(q, url.Values{"state": {"wrong"}, "code": {"rejected"}}, 400)
	callback(q, url.Values{"state": {q.Get("state"), "duplicate"}, "code": {"rejected"}}, 400)
	if !status().Pending {
		t.Fatal("invalid callback consumed the attempt")
	}
	callback(q, url.Values{"error": {"access_denied"}, "code": {"rejected"}}, 403)
	callback(begin(""), url.Values{"code": {"missing-client"}}, 400)
	callback(begin(""), url.Values{"client_id": {clientID}, "iss": {"https://other.example"}, "code": {"bad-issuer"}}, 400)
	if exchanges.Load() != 0 {
		t.Fatal("exchanged an invalid callback")
	}
	for _, code := range []string{"wrong-nonce", "wrong-audience", "wrong-signature", "no-plan"} {
		callback(begin(""), url.Values{"client_id": {clientID}, "code": {code}}, 403)
		if s := status(); s.Active != "" || s.Pending || len(s.Registrations) != 0 {
			t.Fatalf("accepted invalid sign-in %s", code)
		}
	}
	callback(begin(""), url.Values{"client_id": {clientID}, "code": {"approved"}}, 200)
	current := status()
	if current.Reference == "" || current.Active == "" || len(current.Registrations) != 1 || current.Registrations[0].ID != current.Active || current.Pending {
		t.Fatal("missing verified session")
	}
	ctx := t.Context()
	configure := func(reference string) {
		got, err := r.api.command[*protocol.Provider](ctx, "providers.update", planCredentials(r, "chatgpt", reference))
		if err != nil || got.Profile == nil || !got.Profile.InteractiveOnly || got.Profile.EndpointPolicy == nil || got.Profile.EndpointPolicy.FixedURL != resource {
			t.Fatalf("chatgpt connection: %+v %v", got, err)
		}
	}
	probe := func(want protocol.ProbeState) {
		t.Helper()
		result, err := testPlanConnection(r, "chatgpt")
		if err != nil || result.State != want {
			t.Fatalf("chatgpt connection test: got %+v, %v want %s", result, err, want)
		}
	}
	configure("sk-ordinary-key")
	probe(protocol.ProbeInvalidCredentials)
	configure(current.Reference)
	probe(protocol.ProbeReachable)
	catalog, err := r.api.query[*protocol.Page[protocol.ModelInfo]](ctx, "models.list", protocol.ListModelsRequest{Provider: "chatgpt"})
	if err != nil || len(catalog.Data) != 1 || catalog.Data[0].Model != "subscriber-model" || refreshes.Load() != 1 || calls.Load() != 0 {
		t.Fatalf("unexpected plan catalog %+v, %v", catalog, err)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "ChatGPT"}}, fixtureCommandKey("chatgpt-session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "confirm and continue", fixtureCommandKey("start-chatgpt"))
	r = reopenPluginRuntime(t, r, &cfg)
	if status().Reference != current.Reference {
		t.Fatal("restart lost account binding")
	}
	answerPlanQuestion(r, runID)
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	usage := run.Usage.Tokens
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || calls.Load() != 2 || refreshes.Load() != 1 || usage == nil || usage.Input != "18" || usage.Output != "4" || run.Usage.Cost != nil {
		t.Fatalf("chatgpt continuation: %+v usage=%+v", run.Outcome, usage)
	}
	data := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID)
	checkStorage := func(signedIn bool) {
		t.Helper()
		found := false
		err := filepath.WalkDir(data, func(path string, file os.DirEntry, err error) error {
			if err != nil || file.IsDir() {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if file.Name() == "chatgpt.json" {
				found = true
				info, err := file.Info()
				if err != nil {
					return err
				}
				if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
					t.Fatal("session file is accessible to other users")
				}
				if signedIn {
					if !bytes.Contains(raw, []byte("rotated-refresh")) || bytes.Contains(raw, []byte("first-refresh")) {
						t.Fatal("rotation was not persisted atomically")
					}
					return nil
				}
			}
			for _, secret := range []string{"first-refresh", "rotated-refresh", "near-expiry", "fresh-access", "eyJhbGciOiJSUzI1Ni"} {
				if bytes.Contains(raw, []byte(secret)) {
					t.Fatal("token found outside the active credential file")
				}
			}
			return nil
		})
		if err != nil || !found {
			t.Fatalf("missing private registration: %v", err)
		}
	}
	checkStorage(true)
	logout := func(reference, key string) bool {
		return pluginOutput[struct {
			Revoked bool `json:"revoked"`
		}](r, request("flame.coding-plan/sign-out.v1", map[string]string{"reference": reference}), fixtureCommandKey(key)).Revoked
	}
	if !logout(current.Reference, "disconnect") || !logout(current.Reference, "disconnect") || revocations.Load() != 1 || status().Reference != "" {
		t.Fatal("sign out did not end exactly one session")
	}
	checkStorage(false)
	probe(protocol.ProbeInvalidCredentials)
	callback(begin(current.Active), url.Values{"client_id": {"other-client"}, "code": {"rejected"}}, 400)
	callback(begin(current.Active), url.Values{"code": {"wrong-account"}}, 403)
	callback(begin(current.Active), url.Values{"code": {"returning"}}, 200)
	next := status()
	if next.Reference == current.Reference || next.Active != current.Active || len(next.Registrations) != 1 {
		t.Fatal("reused old session or lost registration")
	}
	stale := request("flame.coding-plan/sign-out.v1", map[string]string{"reference": current.Reference})
	refusal := r.pluginRefusal(stale, fixtureCommandKey("stale-sign-out"))
	if refusal.Code != "stale_session" || status().Reference != next.Reference || revocations.Load() != 1 {
		t.Fatal("a stale sign-out affected the new session")
	}
	probe(protocol.ProbeInvalidCredentials)
	configure(next.Reference)
	probe(protocol.ProbeReachable)
	if logout(next.Reference, "disconnect-again") || status().Reference != "" || revocations.Load() != 2 || refreshes.Load() != 2 {
		t.Fatal("unconfirmed remote revocation should still disconnect locally")
	}
	probe(protocol.ProbeInvalidCredentials)
	callback(begin(current.Active), url.Values{"code": {"revoked-at-issuer"}}, 200)
	configure(status().Reference)
	probe(protocol.ProbeInvalidCredentials)
	probe(protocol.ProbeInvalidCredentials)
	if s := status(); s.Active != "" || len(s.Registrations) != 1 || refreshes.Load() != 3 {
		t.Fatal("an unusable refresh token was reused or its registration was lost")
	}
}

func serveChatGPTResponse(t *testing.T, w http.ResponseWriter, req *http.Request, n int32) {
	var input struct {
		Model  string `json:"model"`
		Store  *bool  `json:"store"`
		Stream bool   `json:"stream"`
		Input  []struct {
			Type   string `json:"type"`
			Role   string `json:"role"`
			CallID string `json:"call_id"`
			Tools  []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"input"`
		Tools       any `json:"tools"`
		MaxTokens   any `json:"max_output_tokens"`
		Temperature any `json:"temperature"`
	}
	raw, err := io.ReadAll(req.Body)
	if err != nil || json.Unmarshal(raw, &input) != nil || input.Model != "subscriber-model" || !input.Stream || input.Store == nil || *input.Store || input.Tools != nil || input.MaxTokens != nil || input.Temperature != nil {
		t.Errorf("invalid plan request")
	}
	hasTools, call, reply := false, false, false
	for _, item := range input.Input {
		if item.Role == "system" {
			t.Error("unsupported system role")
		}
		if item.Type == "additional_tools" && item.Role == "developer" {
			for _, tool := range item.Tools {
				hasTools = hasTools || tool.Name == "ask_user"
			}
		}
		call = call || item.Type == "function_call" && item.CallID == "call_1"
		reply = reply || item.Type == "function_call_output" && item.CallID == "call_1"
	}
	if !hasTools || n == 2 && (!call || !reply) {
		t.Errorf("missing tool offer or replay, turn %d", n)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	var output string
	switch n {
	case 1:
		output = `{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ask_user","arguments":"{\"questions\":[{\"question\":\"Continue?\"}]}","status":"completed"}`
		fmt.Fprintf(w, "data: "+`{"type":"response.output_item.added","output_index":0,"item":%s}`+"\n\n", output)
		fmt.Fprintf(w, "data: "+`{"type":"response.output_item.done","output_index":0,"item":%s}`+"\n\n", output)
	case 2:
		output = `{"type":"message","id":"message","role":"assistant","content":[{"type":"output_text","text":"confirmed"}]}`
		fmt.Fprint(w, "data: "+`{"type":"response.output_text.delta","item_id":"message","output_index":0,"content_index":0,"delta":"confirmed"}`+"\n\n")
	default:
		t.Error("unexpected extra generation")
	}
	fmt.Fprintf(w, "data: "+`{"type":"response.completed","response":{"id":"resp_%d","model":"subscriber-model","status":"completed","output":[%s],"usage":{"input_tokens":9,"output_tokens":2,"total_tokens":11}}}`+"\n\n", n, output)
}
