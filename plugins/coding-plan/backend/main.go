package main

import (
	"context"
	"path/filepath"

	"github.com/Tangerg/flame/plugins/coding-plan/internal/account"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider/adapter"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
)

func plans(sessions *accounts) (adapter.Catalog, error) {
	definitions := []adapter.Definition{
		sessions.chatGPT(),
		kimiCode("kimi-code-cn", "https://api.kimi.com/coding/v1"),
		kimiCode("kimi-code-global", "https://api.kimi.ai/coding/v1"),
		openCodeGo(),
		qwenPlan("alibaba-token-plan-cn", "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1"),
		qwenPlan("qwen-token-plan-cn", "https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1"),
		qwenPlan("qwen-token-plan-global", "https://token-plan.maas.qwencloudapi.com/compatible-mode/v1"),
		tencentPlan("tencent-token-plan-cn", "https://tokenhub.tencentmaas.com/plan/v3"),
		tencentPlan("tencent-token-plan-global", "https://tokenhub-intl.tencentcloudmaas.com/plan/v3"),
		glmPlan("zhipu-coding-plan", "https://open.bigmodel.cn/api/coding/paas/v4"),
		glmPlan("zai-coding-plan", "https://api.z.ai/api/coding/paas/v4"),
		mimoPlan("xiaomi-token-plan-cn", "https://token-plan-cn.xiaomimimo.com/v1"),
		mimoPlan("xiaomi-token-plan-sgp", "https://token-plan-sgp.xiaomimimo.com/v1"),
		mimoPlan("xiaomi-token-plan-ams", "https://token-plan-ams.xiaomimimo.com/v1"),
		minimaxPlan("minimax-m-plan-cn", "https://api.minimax.cn"),
		minimaxPlan("minimax-m-plan-global", "https://api.minimax.io"),
		stepPlan("stepfun-step-plan-cn", "https://api.stepfun.com/step_plan/v1"),
		stepPlan("stepfun-step-plan-global", "https://api.stepfun.ai/step_plan/v1"),
		scnet(),
		gateway("umans-coding-plan", "https://api.code.umans.ai/v1",
			"umans-glm-5.4", "umans-glm-5.3", "umans-kimi-k3.1-pro", "umans-deepseek-v4.1-flash", "umans-ergo"),
		gateway("kuae-coding-plan", "https://coding-plan-endpoint.kuaecloud.net/v1", "GLM-4.7"),
		gateway("baidu-token-plan-personal", "https://qianfan.baidubce.com/v2/tokenplan/personal", "deepseek-v4-pro"),
		gateway("baidu-token-plan-team", "https://qianfan.baidubce.com/v2/tokenplan/team",
			"deepseek-v4.1-flash-1017", "deepseek-v4-pro-0813", "glm-5.3", "glm-5.3-flash"),
		// Enterprise grants are per key. Keep the administrator's routing choice.
		gateway("tencent-token-plan-enterprise-cn", "https://tokenhub.tencentmaas.com/plan/v3", "auto"),
		gateway("tencent-token-plan-enterprise-sgp", "https://tokenhub-intl.tencentmaas.com/plan/v3", "auto"),
		gateway("huawei-token-plan", "https://api.modelarts-maas.com/plan/v2", "tokenplan", "GLM-5.3", "DeepSeek-V4.1-Flash-1017"),
		gateway("iflytek-coding-plan", "https://maas-coding-api.cn-huabei-1.xf-yun.com/v2",
			"xsparkx2agent", "astron-code-latest", "xsparkx2", "xsparkx2flash", "xopglm52", "xopglm51", "xopdeepseekv4pro", "xopdeepseekv4flash"),
		gateway("compshare-coding-plan", "https://cp.compshare.cn/v1", "deepseek-v4-flash", "glm-5.1", "kimi-k2.6", "MiniMax-M2.7"),
		jdToken("jdcloud-token-plan-personal"),
		jdToken("jdcloud-token-plan-team"),
		alibabaCoding("alibaba-coding-plan-cn", "https://coding.dashscope.aliyuncs.com/v1"),
		alibabaCoding("alibaba-coding-plan-global", "https://coding-intl.dashscope.aliyuncs.com/v1"),
		tencentCoding(),
		synthetic(),
		nanoGPT(),
		poe(),
		gateway("ollama-cloud", "https://ollama.com/v1", "gemma4:31b", "glm-5.3", "glm-5.1", "kimi-k2.6"),
	}
	return adapter.NewCatalog(append(definitions, arkPlans()...)...)
}

func declare(data string) (backend.Unit, error) {
	sessions := &accounts{path: filepath.Join(data, "chatgpt.json")}
	catalog, err := plans(sessions)
	if err != nil {
		return backend.Unit{}, err
	}
	unit, err := catalog.Unit()
	if err != nil {
		return backend.Unit{}, err
	}
	capability, err := account.Capability()
	if err != nil {
		return backend.Unit{}, err
	}
	unit.Contributions[account.Export] = capability
	prepare := unit.Prepare
	unit.Prepare = func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
		prepared, err := prepare(ctx, setup)
		if err != nil {
			return backend.Prepared{}, err
		}
		db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "coding-plan.db"))
		if err != nil {
			return backend.Prepared{}, err
		}
		if err := setup.Cleanup("chatgpt sign-in", sessions.close); err != nil {
			return backend.Prepared{}, err
		}
		methods, err := sessions.methods(db)
		if err != nil {
			return backend.Prepared{}, err
		}
		prepared.Contributions[account.Export] = methods
		prepared.Receipts = pluginstorage.Receipts(db)
		return prepared, nil
	}
	return unit, nil
}
func main() { backend.Main(declare) }
