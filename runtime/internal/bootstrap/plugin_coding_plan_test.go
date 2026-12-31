package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func codingPlanPackage(t *testing.T, listener string) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "coding-plan")
	if err := os.CopyFS(source, os.DirFS(filepath.Join(firstPartyPackages, "coding-plan"))); err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := goruntime.Caller(0)
	instrumentBackend(t, source, func(entry string) fixtureBackend {
		build := exec.CommandContext(t.Context(), "go", "test", "-c", "-mod=readonly", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(source, entry), "./coding-plan/backend")
		build.Dir = filepath.Join(filepath.Dir(file), "../../../plugins")
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build coding plan test process: %v: %s", err, output)
		}
		return fixtureBackend{Entry: entry, Runtime: "native", Args: []string{"serve-loopback", listener}}
	})
	return source
}

func TestKimiCodeSubscriptionSurvivesRunRestart(t *testing.T) {
	const provider = "kimi-code-cn"
	const model = "k3.2-flash"
	var probes, calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "api.kimi.com" || r.UserAgent() != "Flame" {
			t.Errorf("unexpected destination or client identity: %q, %q", r.Host, r.UserAgent())
		}
		expected := "Bearer plan-key"
		if calls.Load() > 0 {
			expected = "Bearer replacement-key"
		}
		if r.Header.Get("Authorization") != expected {
			http.Error(w, `{"error":{"message":"invalid key"}}`, http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /coding/v1/models":
			probes.Add(1)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[{"id":"k3.2-flash","object":"model"}]}`)
		case "POST /coding/v1/chat/completions":
			var input struct {
				Model    string `json:"model"`
				Stream   bool   `json:"stream"`
				Effort   string `json:"reasoning_effort"`
				Messages []struct {
					Role      string `json:"role"`
					Reasoning string `json:"reasoning_content"`
				} `json:"messages"`
			}
			if err := json.UnmarshalRead(r.Body, &input); err != nil || !input.Stream || input.Model != model || input.Effort != "max" {
				t.Errorf("invalid Kimi request: model=%q stream=%t effort=%q err=%v", input.Model, input.Stream, input.Effort, err)
				http.Error(w, "bad request", 400)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			switch calls.Add(1) {
			case 1:
				fmt.Fprint(w, "data: "+`{"id":"k1","model":"k3.2-flash","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"need confirmation"}}]}`+"\n\n")
				fmt.Fprint(w, "data: "+`{"id":"k1","model":"k3.2-flash","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"type":"function","id":"ask-user","function":{"name":"ask_user","arguments":"{\"questions\":[{\"question\":\"Continue?\"}]}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":7,"total_tokens":19}}`+"\n\n")
			case 2:
				replay, tool := false, false
				for _, msg := range input.Messages {
					replay = replay || msg.Role == "assistant" && msg.Reasoning == "need confirmation"
					tool = tool || msg.Role == "tool"
				}
				if !replay || !tool {
					t.Errorf("Kimi continuation lost reasoning or tool result: replay=%v tool=%v", replay, tool)
				}
				fmt.Fprint(w, "data: "+`{"id":"k2","model":"k3.2-flash","choices":[{"index":0,"delta":{"role":"assistant","content":"confirmed"},"finish_reason":"stop"}],"usage":{"prompt_tokens":20,"completion_tokens":2,"total_tokens":22}}`+"\n\n")
			default:
				t.Error("duplicate Kimi generation")
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.approvalMode = approval.ModeYolo

	selection, err := flamemodel.NewWithReasoningEffort(provider, model, "max")
	if err != nil {
		t.Fatal(err)
	}
	cfg.defaultSelection = selection
	r := poMCPOpen(t, cfg)
	activateProviderPackage(r, codingPlanPackage(t, upstream.Listener.Addr().String()))
	ctx := t.Context()
	configure := func(key, command string) *protocol.Provider {
		return r.must(delivery.ProvidersUpdate, planCredentials(r, provider, key), fixtureCommandKey(command)).(*protocol.Provider)
	}
	rejected := configure("wrong-key", "save-invalid")
	if rejected.Profile == nil || !rejected.Profile.InteractiveOnly || rejected.Profile.EndpointPolicy == nil || rejected.Profile.EndpointPolicy.FixedURL != "https://api.kimi.com/coding/v1" || rejected.Profile.EmbeddingCapable {
		t.Fatal("subscription constraints missing from provider settings")
	}
	result, err := testPlanConnection(r, provider)
	if err != nil || result.State != protocol.ProbeInvalidCredentials {
		t.Fatalf("rejected subscription key: %+v %v", result, err)
	}
	configure("plan-key", "save-kimi")
	override := planCredentials(r, provider, "plan-key")
	override.BaseURL = protocol.Set("https://other.example/v1")
	if _, err := r.api.command[*protocol.Provider](ctx, "providers.update", override); !errors.Is(err, protocol.ErrEndpointForbidden) {
		t.Fatalf("fixed endpoint accepted an override: %v", err)
	}
	catalog, err := r.api.query[*protocol.Page[protocol.ModelInfo]](ctx, "models.list", protocol.ListModelsRequest{Provider: provider})
	if err != nil || len(catalog.Data) != 2 || probes.Load() != 0 || calls.Load() != 0 {
		t.Fatalf("expected local plan catalog: %+v %v", catalog, err)
	}
	for _, entry := range catalog.Data {
		if len(entry.Pricing) != 0 {
			t.Fatal("plan model advertised a pay-as-you-go rate")
		}
	}
	result, err = testPlanConnection(r, provider)
	if err != nil || result.State != protocol.ProbeReachable || probes.Load() != 1 || calls.Load() != 0 {
		t.Fatalf("subscription probe: %+v %v", result, err)
	}
	if _, err := selectModelRole(ctx, r.Endpoint(), protocol.RoleUtility, protocol.SessionModel{Provider: provider, Model: model}, fixtureCommandKey("plan-as-utility")); !errors.Is(err, protocol.ErrModelUnavailable) {
		t.Fatalf("utility role was not refused: %v", err)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Kimi Code"}}, fixtureCommandKey("kimi-session")).(*protocol.SessionInfo)
	r.mustFail(delivery.SessionsSetDefaults, protocol.SetSessionDefaultsRequest{SessionID: session.ID, Version: session.Defaults.Version, Model: protocol.Set(protocol.SessionModel{Provider: provider, Model: "unlisted"})}, fixtureCommandKey("unlisted"), protocol.ErrModelUnavailable)
	poMCPActivate(r, filepath.Join(firstPartyPackages, "goals"))
	if _, err := r.api.command[*protocol.Goal](ctx, "goals.start", protocol.StartGoalRequest{SessionKey: session.Key(), SlotVersion: emptyGoalSlot(t, r.api, session.Key()).Version, Objective: "continue in the background", Model: &protocol.SessionModel{Provider: provider, Model: model}}); !errors.Is(err, protocol.ErrModelUnavailable) {
		t.Fatalf("automated goal was not refused: %v", err)
	}
	runID := r.runText(session.ID, "ask for confirmation", fixtureCommandKey("start-kimi"))
	if calls.Load() != 1 {
		t.Fatalf("expected one Kimi call before restart, got %d", calls.Load())
	}
	configure("replacement-key", "replace-kimi")
	r = reopenPluginRuntime(t, r, &cfg)
	answerPlanQuestion(r, runID)
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if finished.Status != protocol.RunStatusFinished || finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed || calls.Load() != 2 || probes.Load() != 1 {
		t.Fatalf("Kimi run did not resume with current credentials: %+v calls=%d probes=%d", finished, calls.Load(), probes.Load())
	}
	usage := finished.Usage.Tokens
	if usage == nil || usage.Input != "32" || usage.Output != "9" || finished.Usage.Cost != nil {
		t.Fatalf("expected both Kimi exchanges with no metered price, got %+v", usage)
	}
}

func answerPlanQuestion(r *poMCPRuntime, runID string) {
	r.respond(replyTo(r.pendingRequest(runID, protocol.RequestQuestion), "Yes"), fixtureCommandKey("answer-"+runID))
}

func planCredentials(r *poMCPRuntime, provider, key string) protocol.UpdateProviderRequest {
	r.t.Helper()
	return protocol.UpdateProviderRequest{Provider: provider, Version: providerConfig(r, provider).Version, Enabled: new(true), Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: &key}}
}
func testPlanConnection(r *poMCPRuntime, provider string) (*protocol.Probe, error) {
	r.t.Helper()
	return r.api.command[*protocol.Probe](r.t.Context(), "providers.test", protocol.TestProviderRequest{Provider: provider, Version: providerConfig(r, provider).Version})
}

type gatewayModel struct {
	id, effort string
	askUser    bool
}

type planGateway struct {
	provider, endpoint, key string
	probe                   protocol.ProbeState
	models                  []gatewayModel
}

func TestCodingPlanGatewayConnections(t *testing.T) {
	glm := []gatewayModel{{"glm-5.4", "high", true}, {"glm-5.3", "", false}, {"glm-5.3-flash", "", false}}
	mimo := []gatewayModel{{"mimo-v2.6-pro", "", true}, {"mimo-v2.6-flash", "", false}, {"mimo-v2.6-pro-ultraspeed", "", false}}
	minimax := []gatewayModel{{"MiniMax-M4", "xhigh", true}, {"MiniMax-M3.1-Flash", "low", false}, {"DeepSeek-Flash", "high", false}}
	step := []gatewayModel{{"step-5", "max", true}, {"step-3.7-flash", "medium", false}, {"step-3.5-flash-2603", "low", false}, {"step-3.5-flash", "", false}, {"deepseek-v4.1-flash", "high", false}}
	gateways := []planGateway{
		{"kimi-code-global", "api.kimi.ai/coding/v1", "kimi-global", protocol.ProbeReachable, []gatewayModel{{id: "k3.1-pro"}}},
		{"opencode-go", "opencode.ai/inference/go/openai/v1", "go-key", protocol.ProbeReachable, []gatewayModel{{id: "glm-5.4"}}},
		{"alibaba-token-plan-cn", "token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1", "sk-sp-bailian", protocol.ProbeUnsupported, []gatewayModel{{id: "qwen3.8-flash"}}},
		{"qwen-token-plan-cn", "token-plan.maas.qianwenaiapi.com/compatible-mode/v1", "sk-sp-qianwen", protocol.ProbeUnsupported, []gatewayModel{{id: "qwen4-max"}}},
		{"qwen-token-plan-global", "token-plan.maas.qwencloudapi.com/compatible-mode/v1", "sk-sp-qwen", protocol.ProbeUnsupported, []gatewayModel{{id: "deepseek-v4-pro"}}},
		{"tencent-token-plan-cn", "tokenhub.tencentmaas.com/plan/v3", "sk-tp-domestic", protocol.ProbeUnsupported, []gatewayModel{{id: "hy4"}}},
		{"tencent-token-plan-global", "tokenhub-intl.tencentcloudmaas.com/plan/v3", "sk-tp-global", protocol.ProbeUnsupported, []gatewayModel{{id: "kimi-k3.1-pro"}}},
		{"zhipu-coding-plan", "open.bigmodel.cn/api/coding/paas/v4", "zhipu-cn", protocol.ProbeUnsupported, glm},
		{"zai-coding-plan", "api.z.ai/api/coding/paas/v4", "zai-global", protocol.ProbeUnsupported, glm},
		{"xiaomi-token-plan-cn", "token-plan-cn.xiaomimimo.com/v1", "tp-cn", protocol.ProbeReachable, mimo},
		{"xiaomi-token-plan-sgp", "token-plan-sgp.xiaomimimo.com/v1", "ttp-sgp", protocol.ProbeUnsupported, mimo},
		{"xiaomi-token-plan-ams", "token-plan-ams.xiaomimimo.com/v1", "tp-ams", protocol.ProbeReachable, mimo},
		{"minimax-m-plan-cn", "api.minimax.cn/anthropic", "sk-cp-cn", protocol.ProbeReachable, minimax},
		{"minimax-m-plan-global", "api.minimax.io/anthropic", "sk-cp-global", protocol.ProbeReachable, minimax},
		{"stepfun-step-plan-cn", "api.stepfun.com/step_plan/v1", "step-cn", protocol.ProbeUnsupported, step},
		{"stepfun-step-plan-global", "api.stepfun.ai/step_plan/v1", "step-global", protocol.ProbeUnsupported, step},
		{"scnet-token-plan", "api.scnet.cn/api/llm/v1", "sk-tp-scnet", protocol.ProbeUnsupported, []gatewayModel{{id: "DeepSeek-V4.1-Flash", askUser: true}}},
		{"volcengine-coding-plan", "ark.cn-beijing.volces.com/api/coding/v3", "ark-coding", protocol.ProbeUnsupported, []gatewayModel{{id: "glm-5.4", askUser: true}}},
		{"umans-coding-plan", "api.code.umans.ai/v1", "umans-key", protocol.ProbeUnsupported, []gatewayModel{{id: "umans-glm-5.4", askUser: true}}},
		{"kuae-coding-plan", "coding-plan-endpoint.kuaecloud.net/v1", "kuae-key", protocol.ProbeUnsupported, []gatewayModel{{id: "GLM-4.7", askUser: true}}},
		{"volcengine-agent-plan", "ark.cn-beijing.volces.com/api/plan/v3", "ark-agent", protocol.ProbeUnsupported, []gatewayModel{{id: "doubao-seed-evolving", askUser: true}}},
		{"byteplus-agent-plan", "ark.ap-southeast.bytepluses.com/api/plan/v3", "byte-agent", protocol.ProbeUnsupported, []gatewayModel{{id: "dola-seed-2.1-turbo", askUser: true}}},
		{"byteplus-coding-plan", "ark.ap-southeast.bytepluses.com/api/coding/v3", "byte-code", protocol.ProbeUnsupported, []gatewayModel{{id: "dola-seed-2.0-pro", askUser: true}}},
		{"baidu-token-plan-personal", "qianfan.baidubce.com/v2/tokenplan/personal", "qianfan-personal", protocol.ProbeUnsupported, []gatewayModel{{id: "deepseek-v4-pro", askUser: true}}},
		{"baidu-token-plan-team", "qianfan.baidubce.com/v2/tokenplan/team", "qianfan-team", protocol.ProbeUnsupported, []gatewayModel{{id: "deepseek-v4.1-flash-1017", askUser: true}}},
		{"tencent-token-plan-enterprise-cn", "tokenhub.tencentmaas.com/plan/v3", "enterprise-cn", protocol.ProbeUnsupported, []gatewayModel{{id: "auto", askUser: true}}},
		{"tencent-token-plan-enterprise-sgp", "tokenhub-intl.tencentmaas.com/plan/v3", "enterprise-sgp", protocol.ProbeUnsupported, []gatewayModel{{id: "auto", askUser: true}}},
		{"huawei-token-plan", "api.modelarts-maas.com/plan/v2", "maas-huawei", protocol.ProbeUnsupported, []gatewayModel{{id: "tokenplan", askUser: true}}},
		{"iflytek-coding-plan", "maas-coding-api.cn-huabei-1.xf-yun.com/v2", "astron-key", protocol.ProbeUnsupported, []gatewayModel{{id: "xsparkx2agent", askUser: true}}},
		{"compshare-coding-plan", "cp.compshare.cn/v1", "compshare-key", protocol.ProbeUnsupported, []gatewayModel{{id: "deepseek-v4-flash", askUser: true}}},
		{"synthetic", "api.synthetic.new/openai/v1", "synthetic-key", protocol.ProbeReachable, []gatewayModel{{id: "hf:deepseek-ai/DeepSeek-V4.1-Flash-1214", askUser: true}}},
		{"nanogpt-pro", "api.nano-gpt.com/api/v1", "nano-key", protocol.ProbeReachable, []gatewayModel{{id: "z-ai/glm-5.3", askUser: true}}},
		{"poe", "api.poe.com/v1", "poe-key", protocol.ProbeReachable, []gatewayModel{{id: "GPT-5.4", askUser: true}}},
		{"ollama-cloud", "ollama.com/v1", "ollama-key", protocol.ProbeUnsupported, []gatewayModel{{id: "gemma4:31b", askUser: true}}},
		{"alibaba-coding-plan-cn", "coding.dashscope.aliyuncs.com/v1", "sk-sp-legacy-cn", protocol.ProbeUnsupported, []gatewayModel{{id: "qwen3.7-plus", askUser: true}}},
		{"alibaba-coding-plan-global", "coding-intl.dashscope.aliyuncs.com/v1", "sk-sp-legacy-global", protocol.ProbeUnsupported, []gatewayModel{{id: "qwen3.7-plus", askUser: true}}},
		{"tencent-coding-plan", "api.lkeap.cloud.tencent.com/coding/v3", "sk-sp-legacy-tencent", protocol.ProbeUnsupported, []gatewayModel{{id: "tc-code-latest", askUser: true}}},
		{"jdcloud-token-plan-personal", "modelservice.jdcloud.com/tokenPlan/openai/v1", "pk-personal", protocol.ProbeUnsupported, []gatewayModel{{id: "maas-token-latest", askUser: true}}},
		{"jdcloud-token-plan-team", "modelservice.jdcloud.com/tokenPlan/openai/v1", "pk-team", protocol.ProbeUnsupported, []gatewayModel{{id: "maas-token-latest", askUser: true}}},
	}
	var reads, calls atomic.Int32
	var generation atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.UserAgent() != "Flame" {
			t.Errorf("missing Flame identity on %s", req.Host)
		}
		switch req.Method {
		case http.MethodGet:
			reads.Add(1)
			servePlanProbe(t, w, req)
			return
		case http.MethodPost:
			calls.Add(1)
			if handle, ok := generation.Load().(http.HandlerFunc); ok {
				handle(w, req)
				return
			}
		}
		t.Errorf("unexpected %s %s%s", req.Method, req.Host, req.URL.Path)
		http.NotFound(w, req)
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("opencode-go", "glm-5.4")
	cfg.approvalMode = approval.ModeYolo

	r := poMCPOpen(t, cfg)
	activateProviderPackage(r, codingPlanPackage(t, upstream.Listener.Addr().String()))
	ctx := t.Context()
	configure := func(provider, key string) *protocol.Provider {
		t.Helper()
		result, err := r.api.command[*protocol.Provider](ctx, "providers.update", planCredentials(r, provider, key))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	probe := func(provider string, want protocol.ProbeState, expectedReads int32) {
		t.Helper()
		before := reads.Load()
		result, err := testPlanConnection(r, provider)
		if err != nil || result.State != want {
			t.Fatalf("%s connection test: got %+v, %v, want %s", provider, result, err, want)
		}
		if reads.Load()-before != expectedReads || calls.Load() != 0 {
			t.Fatalf("%s connection test sent %d reads and %d generations", provider, reads.Load()-before, calls.Load())
		}
	}
	for _, tc := range []struct {
		provider, key string
		want          protocol.ProbeState
	}{
		{"synthetic", "no-plan", protocol.ProbeNotEntitled},
		{"synthetic", "empty", protocol.ProbeQuotaExhausted},
		{"synthetic", "malformed", protocol.ProbeFailed},
		{"nanogpt-pro", "inactive", protocol.ProbeNotEntitled},
		{"nanogpt-pro", "balance", protocol.ProbeInvalidCredentials},
		{"nanogpt-pro", "empty", protocol.ProbeQuotaExhausted},
		{"nanogpt-pro", "malformed", protocol.ProbeFailed},
		{"poe", "empty", protocol.ProbeQuotaExhausted},
		{"poe", "malformed", protocol.ProbeFailed},
		{"opencode-go", "invalid", protocol.ProbeInvalidCredentials},
		{"opencode-go", "no-plan", protocol.ProbeNotEntitled},
		{"opencode-go", "exhausted", protocol.ProbeQuotaExhausted},
		{"opencode-go", "incomplete", protocol.ProbeFailed},
		{"opencode-go", "redirect", protocol.ProbeFailed},
		{"xiaomi-token-plan-cn", "tp-invalid", protocol.ProbeInvalidCredentials},
		{"xiaomi-token-plan-cn", "tp-empty", protocol.ProbeQuotaExhausted},
		{"xiaomi-token-plan-cn", "tp-incomplete", protocol.ProbeFailed},
		{"xiaomi-token-plan-sgp", "tp-sgp", protocol.ProbeReachable},
		{"minimax-m-plan-global", "sk-cp-invalid", protocol.ProbeInvalidCredentials},
		{"minimax-m-plan-global", "sk-cp-denied", protocol.ProbeNotEntitled},
		{"minimax-m-plan-global", "sk-cp-week", protocol.ProbeQuotaExhausted},
		{"minimax-m-plan-global", "sk-cp-incomplete", protocol.ProbeFailed},
	} {
		configure(tc.provider, tc.key)
		probe(tc.provider, tc.want, 1)
	}
	for _, gateway := range gateways {
		if strings.HasPrefix(gateway.key, "sk-") || strings.HasPrefix(gateway.key, "tp-") || strings.HasPrefix(gateway.key, "ttp-") || strings.HasPrefix(gateway.key, "pk-") {
			configure(gateway.provider, "sk-ordinary-api-key")
			probe(gateway.provider, protocol.ProbeInvalidCredentials, 0)
		}
		got := configure(gateway.provider, gateway.key)
		if got.Profile == nil || !got.Profile.InteractiveOnly || got.Profile.EndpointPolicy == nil || got.Profile.EmbeddingCapable || got.Profile.EndpointPolicy.FixedURL != "https://"+gateway.endpoint {
			t.Fatalf("unexpected %s connection policy: %+v", gateway.provider, got)
		}
		expectedReads := int32(1)
		if gateway.probe == protocol.ProbeUnsupported {
			expectedReads = 0
		}
		probe(gateway.provider, gateway.probe, expectedReads)
	}
	verifiedReads := reads.Load()
	generate := func(provider string, model gatewayModel) protocol.Run {
		t.Helper()
		session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: provider}})
		if err != nil {
			t.Fatal(err)
		}
		started, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Complete this task."}}, &protocol.RunOptions{Model: &protocol.SessionModel{Provider: provider, Model: model.id, ReasoningEffort: model.effort}})
		if err != nil {
			t.Fatalf("%s/%s start: %v", provider, model.id, err)
		}
		awaitBoundary(t, events, provider)
		if model.askUser {
			answerPlanQuestion(r, started.RunID)
		}
		run, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
		if err != nil || run.Run.Outcome == nil {
			t.Fatalf("%s run did not settle: %+v, %v", provider, run, err)
		}
		return run.Run
	}
	for _, gateway := range gateways {
		for _, model := range gateway.models {
			t.Logf("%s/%s", gateway.provider, model.id)
			before := calls.Load()
			generation.Store(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				servePlanGeneration(t, w, req, gateway, model, calls.Load() == before+2)
			}))
			run := generate(gateway.provider, model)
			want := int32(1)
			if model.askUser {
				want = 2
			}
			if gateway.provider == "synthetic" || gateway.provider == "nanogpt-pro" {
				verifiedReads += want
			}
			if run.Outcome.Kind != runoutcome.Completed || calls.Load()-before != want || reads.Load() != verifiedReads {
				t.Fatalf("%s/%s run: %+v, generations=%d", gateway.provider, model.id, run.Outcome, calls.Load()-before)
			}
			if usage := run.Usage.Tokens; usage == nil || usage.Input != fmt.Sprint(9*want) || usage.Output != fmt.Sprint(2*want) || run.Usage.Cost != nil {
				t.Fatalf("%s/%s usage: %+v", gateway.provider, model.id, usage)
			}
		}
	}
	before := calls.Load()
	configure("minimax-m-plan-cn", "sk-api-ordinary")
	rejected := generate("minimax-m-plan-cn", gatewayModel{id: "MiniMax-M4"})
	if rejected.Outcome.Kind != runoutcome.Failed || calls.Load() != before {
		t.Fatalf("expected MiniMax to reject a metered key before dispatch: %+v, calls=%d", rejected.Outcome, calls.Load()-before)
	}
	for _, trial := range []struct{ provider, key, model string }{
		{"nanogpt-pro", "balance", "z-ai/glm-5.3"},
		{"nanogpt-pro", "malformed", "z-ai/glm-5.3"},
		{"synthetic", "empty", "hf:deepseek-ai/DeepSeek-V4.1-Flash-1214"},
	} {
		configure(trial.provider, trial.key)
		run := generate(trial.provider, gatewayModel{id: trial.model})
		verifiedReads++
		if trial.key == "empty" && (run.Outcome.Problem == nil || run.Outcome.Problem.Code != protocol.ProblemRateLimited) {
			t.Fatalf("exhausted subscription was not classified as rate limited: %+v", run.Outcome)
		}
		if run.Outcome.Kind != runoutcome.Failed || calls.Load() != before || reads.Load() != verifiedReads {
			t.Fatalf("%s should fail before generation: outcome=%+v reads=%d calls=%d", trial.provider, run.Outcome, reads.Load(), calls.Load())
		}
	}
	configure("opencode-go", "limit-reached")
	generation.Store(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host+req.URL.Path != "opencode.ai/inference/go/openai/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer limit-reached" {
			t.Error("wrong rate-limited connection")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"error":{"message":"usage limit reached","type":"rate_limit_error"}}`)
	}))
	limited := generate("opencode-go", gatewayModel{id: "glm-5.4"})
	if limited.Outcome.Kind != runoutcome.Failed || limited.Outcome.Problem == nil ||
		limited.Outcome.Problem.Code != protocol.ProblemRateLimited || calls.Load() != before+1 || reads.Load() != verifiedReads {
		t.Fatalf("expected one rate-limited generation without fallback, got %+v, calls=%d", limited.Outcome, calls.Load()-before)
	}
}

func servePlanProbe(t *testing.T, w http.ResponseWriter, req *http.Request) {
	target := req.Host + req.URL.RequestURI()
	key := req.Header.Get("Authorization")
	w.Header().Set("Content-Type", "application/json")
	switch target {
	case "api.synthetic.new/v2/quotas":
		switch key {
		case "Bearer no-plan":
			fmt.Fprint(w, `{"subscription":null}`)
		case "Bearer empty":
			fmt.Fprint(w, `{"subscription":{"limit":135,"requests":135}}`)
		case "Bearer malformed":
			fmt.Fprint(w, `{"subscription":{"limit":135}}`)
		case "Bearer synthetic-key":
			fmt.Fprint(w, `{"subscription":{"limit":135,"requests":10}}`)
		default:
			t.Error("unexpected Synthetic key")
		}
	case "api.nano-gpt.com/api/subscription/v1/usage":
		switch key {
		case "Bearer inactive":
			fmt.Fprint(w, `{"active":false}`)
		case "Bearer malformed":
			fmt.Fprint(w, `{"active":true,"routing":{"recommendedMode":"subscription","subscriptionQuotaAvailable":true}}`)
		case "Bearer balance", "Bearer empty", "Bearer nano-key":
			fmt.Fprintf(w, `{"active":true,"routing":{"recommendedMode":"subscription","subscriptionQuotaAvailable":%t,"paidSpendPolicyAllowsBalance":%t}}`, key != "Bearer empty", key == "Bearer balance")
		default:
			t.Error("unexpected NanoGPT key")
		}
	case "api.poe.com/usage/current_balance":
		switch key {
		case "Bearer empty":
			fmt.Fprint(w, `{"current_point_balance":0}`)
		case "Bearer malformed":
			fmt.Fprint(w, `{}`)
		case "Bearer poe-key":
			fmt.Fprint(w, `{"current_point_balance":25000}`)
		default:
			t.Error("unexpected Poe key")
		}
	case "api.kimi.ai/coding/v1/models":
		if key != "Bearer kimi-global" {
			t.Error("wrong Kimi credential")
		}
		fmt.Fprint(w, `{"object":"list","data":[{"id":"k3.1-pro","object":"model"}]}`)
	case "opencode.ai/inference/go/v1/usage":
		switch key {
		case "Bearer invalid":
			w.WriteHeader(http.StatusUnauthorized)
		case "Bearer no-plan":
			w.WriteHeader(http.StatusForbidden)
		case "Bearer redirect":
			http.Redirect(w, req, "https://other.example/usage", http.StatusFound)
		case "Bearer incomplete":
			fmt.Fprint(w, `{"usage":{"rolling":{"status":"ok"}}}`)
		case "Bearer exhausted", "Bearer go-key":
			status := "ok"
			if key == "Bearer exhausted" {
				status = "rate-limited"
			}
			fmt.Fprintf(w, `{"usage":{"rolling":{"status":"ok"},"weekly":{"status":%q},"monthly":{"status":"ok"}}}`, status)
		default:
			t.Error("wrong OpenCode credential")
		}
	case "token-plan-cn.xiaomimimo.com/v1/platform/token_plan", "token-plan-sgp.xiaomimimo.com/v1/platform/token_plan", "token-plan-ams.xiaomimimo.com/v1/platform/token_plan":
		switch key {
		case "Bearer tp-invalid":
			w.WriteHeader(http.StatusUnauthorized)
		case "Bearer tp-empty":
			fmt.Fprint(w, `{"object":"token_plan","quota":{"remaining_credits":0}}`)
		case "Bearer tp-incomplete":
			fmt.Fprint(w, `{"object":"token_plan","quota":{}}`)
		default:
			cluster, _, _ := strings.Cut(strings.TrimPrefix(req.Host, "token-plan-"), ".")
			if key != "Bearer tp-"+cluster {
				t.Error("MiMo key reached the wrong cluster or a team key was probed")
			}
			fmt.Fprint(w, `{"object":"token_plan","quota":{"remaining_credits":8500000}}`)
		}
	case "api.minimax.cn/backend/account/token_plan/remains_percent", "api.minimax.io/backend/account/token_plan/remains_percent":
		switch key {
		case "Bearer sk-cp-invalid":
			fmt.Fprint(w, `{"base_resp":{"status_code":1016}}`)
		case "Bearer sk-cp-denied":
			fmt.Fprint(w, `{"base_resp":{"status_code":1003}}`)
		case "Bearer sk-cp-week":
			fmt.Fprint(w, `{"base_resp":{"status_code":0},"model_remains":[{"model_name":"general","current_interval_status":1,"current_weekly_status":2}]}`)
		case "Bearer sk-cp-incomplete":
			fmt.Fprint(w, `{"base_resp":{},"model_remains":[{"model_name":"general","current_weekly_status":1}]}`)
		default:
			if !(req.Host == "api.minimax.cn" && key == "Bearer sk-cp-cn" || req.Host == "api.minimax.io" && key == "Bearer sk-cp-global") {
				t.Error("wrong MiniMax subscription key")
			}
			fmt.Fprint(w, `{"base_resp":{"status_code":0},"model_remains":[{"model_name":"general","current_interval_status":2,"current_weekly_status":1}]}`)
		}
	default:
		t.Errorf("unexpected GET %s", target)
		http.NotFound(w, req)
	}
}

func servePlanGeneration(t *testing.T, w http.ResponseWriter, req *http.Request, gateway planGateway, model gatewayModel, resumed bool) {
	target := req.Host + req.URL.RequestURI()
	if strings.HasSuffix(gateway.endpoint, "/anthropic") {
		if target != gateway.endpoint+"/v1/messages" || req.Header.Get("X-Api-Key") != gateway.key || req.Header.Get("Authorization") != "" || req.Header.Get("Anthropic-Version") != "2023-06-01" {
			t.Errorf("wrong MiniMax destination or authentication on %s", target)
		}
		servePlanMessages(t, w, req, model, resumed)
		return
	}
	if target != gateway.endpoint+"/chat/completions" || req.Header.Get("Authorization") != "Bearer "+gateway.key {
		t.Errorf("wrong chat destination or credential on %s", target)
	}
	var input struct {
		Model   string `json:"model"`
		Stream  bool   `json:"stream"`
		Effort  string `json:"reasoning_effort"`
		Format  string `json:"reasoning_format"`
		Options struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
		Messages []struct {
			Role       string `json:"role"`
			Reasoning  string `json:"reasoning_content"`
			ToolCallID string `json:"tool_call_id"`
			ToolCalls  []struct {
				ID string `json:"id"`
			} `json:"tool_calls"`
		} `json:"messages"`
	}
	if err := json.UnmarshalRead(req.Body, &input); err != nil || input.Model != model.id || !input.Stream || !input.Options.IncludeUsage || input.Effort != model.effort {
		t.Errorf("unexpected %s request: model=%s effort=%s stream=%t usage=%t err=%v", gateway.provider, input.Model, input.Effort, input.Stream, input.Options.IncludeUsage, err)
	}
	if strings.HasPrefix(gateway.provider, "stepfun-") && input.Format != "deepseek-style" {
		t.Error("Step Plan did not request reasoning_content")
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if model.askUser && !resumed {
		fmt.Fprintf(w, "data: "+`{"id":"ask","model":%q,"choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"confirm"}}]}`+"\n\n", model.id)
		fmt.Fprintf(w, "data: "+`{"id":"ask","model":%q,"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"type":"function","id":"ask1","function":{"name":"ask_user","arguments":"{\"questions\":[{\"question\":\"Continue?\"}]}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":9,"completion_tokens":2,"total_tokens":11}}`+"\n\n", model.id)
	} else {
		if resumed {
			replayed := false
			for i, reply := range input.Messages {
				if i == 0 || reply.Role != "tool" || reply.ToolCallID != "ask1" {
					continue
				}
				ask := input.Messages[i-1]
				replayed = ask.Role == "assistant" && ask.Reasoning == "confirm" &&
					len(ask.ToolCalls) == 1 && ask.ToolCalls[0].ID == reply.ToolCallID
			}
			if !replayed {
				t.Errorf("%s lost reasoning, tool call or reply", gateway.provider)
			}
		}
		fmt.Fprintf(w, "data: "+`{"id":"reply","model":%q,"choices":[{"index":0,"delta":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":2,"total_tokens":11}}`+"\n\n", model.id)
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func servePlanMessages(t *testing.T, w http.ResponseWriter, req *http.Request, model gatewayModel, resumed bool) {
	var input struct {
		Model     string `json:"model"`
		Stream    bool   `json:"stream"`
		MaxTokens int    `json:"max_tokens"`
		Config    struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type      string `json:"type"`
				ID        string `json:"id"`
				Thinking  string `json:"thinking"`
				Signature string `json:"signature"`
				ToolID    string `json:"tool_use_id"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.UnmarshalRead(req.Body, &input); err != nil || input.Model != model.id || !input.Stream || input.Config.Effort != model.effort || input.MaxTokens <= 0 {
		t.Errorf("unexpected Messages request: model=%s effort=%s stream=%t err=%v", input.Model, input.Config.Effort, input.Stream, err)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(name, fields string) {
		fmt.Fprintf(w, "event: %s\ndata: {\"type\":%q%s}\n\n", name, name, fields)
	}
	event("message_start", fmt.Sprintf(`,"message":{"id":"msg_test","type":"message","role":"assistant","model":%q,"content":[],"usage":{"input_tokens":9,"output_tokens":0}}`, model.id))
	if model.askUser && !resumed {
		event("content_block_start", `,"index":0,"content_block":{"type":"thinking","thinking":"","signature":""}`)
		event("content_block_delta", `,"index":0,"delta":{"type":"thinking_delta","thinking":"confirm"}`)
		event("content_block_delta", `,"index":0,"delta":{"type":"signature_delta","signature":"original-signature"}`)
		event("content_block_stop", `,"index":0`)
		event("content_block_start", `,"index":1,"content_block":{"type":"tool_use","id":"ask1","name":"ask_user","input":{}}`)
		event("content_block_delta", `,"index":1,"delta":{"type":"input_json_delta","partial_json":"{\"questions\":[{\"question\":\"Continue?\"}]}"}`)
		event("content_block_stop", `,"index":1`)
		event("message_delta", `,"delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":2}`)
	} else {
		if resumed {
			replayed := false
			for i, reply := range input.Messages {
				if i == 0 || reply.Role != "user" || len(reply.Content) == 0 ||
					reply.Content[0].Type != "tool_result" || reply.Content[0].ToolID != "ask1" {
					continue
				}
				ask := input.Messages[i-1]
				replayed = ask.Role == "assistant" && len(ask.Content) == 2 &&
					ask.Content[0].Type == "thinking" && ask.Content[0].Thinking == "confirm" &&
					ask.Content[0].Signature == "original-signature" &&
					ask.Content[1].Type == "tool_use" && ask.Content[1].ID == reply.Content[0].ToolID
			}
			if !replayed {
				t.Error("MiniMax lost signed thinking, tool call or reply")
			}
		}
		event("content_block_start", `,"index":0,"content_block":{"type":"text","text":"done"}`)
		event("content_block_stop", `,"index":0`)
		event("message_delta", `,"delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}`)
	}
	event("message_stop", "")
}
