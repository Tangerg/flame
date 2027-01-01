# Coding Plan

`flame.coding-plan` is a standalone native model adapter. It does not require
`flame.providers`. The shipped preset selects the adapter for its own provider
IDs on first initialization. Existing installations require explicit package
installation, enablement and provider selection.

## Sign in with ChatGPT

The `chatgpt` provider uses [Sign in with ChatGPT for local open-source apps](https://developers.openai.com/siwc/token-sharing-open-source).
Check eligibility with OpenAI before offering this flow in a paid or remotely
hosted distribution. The regular `openai` provider keeps its own API key.
MiniMax and Kimi continue to use subscription keys.

1. Enable Coding Plan and select its `model-provider` contribution for
   `flame.model-provider.v1/chatgpt`. Open **Settings → ChatGPT**.
2. Choose **Sign in**. The sign-in page opens in the browser, or through
   **Open sign-in page** where the browser does not let Flame open it. Use the
   machine running Flame and approve ChatGPT plan access. The one-time
   loopback callback expires after five minutes.
3. Flame puts the plan to use as soon as the browser says that you are signed
   in. When Settings was closed in the meantime, choose **Use this plan**.
   Select a model from the account's current list. Eligible messages count
   against your [ChatGPT usage limits](https://chatgpt.com/settings/usage).
4. **Sign out** before switching accounts. Flame attempts to revoke the
   renewable session and removes local tokens even if revocation cannot be
   confirmed. In that case, disconnect Flame in ChatGPT settings as well.

The plugin uses [dynamic registration and PKCE](https://developers.openai.com/siwc/token-sharing-open-source/sign-in)
and validates the ID token against the issuer's signing keys. It keeps the host
ID and per-account registration across sign-outs. One session is active at a
time. Its tokens rotate in the plugin's private `chatgpt.json` (owner-only on
Unix, unencrypted at rest). Runtime stores an opaque reference. Signing in
again creates a new reference. A waiting Run uses the currently selected
connection on its next request. Finish pending work before switching accounts.
Revoked refresh tokens require a new sign-in.

Discovery and **Test** read the [account's visible models](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference).
The picker uses model slugs. The plugin checks visibility before each
generation and uses Scope's streaming Responses transport with `store: false`,
full history and client-side functions in developer input. It never reads a
Codex login or falls back to an API key. See the [preview limits](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations).

## Choose a subscription key

1. Select the `model-provider` contribution of `flame.coding-plan` for
   `flame.model-provider.v1/<provider-id>` if it is not already selected.
2. Open **Model providers** in [Model settings](../model-settings/README.md).
   Choose the platform where you bought the plan and save its subscription key.
   Leave the base URL unset, including `FLAME_BASEURL` for the launch provider.
3. Check the result of **Test** below. Select a model included in your plan
   for an interactive conversation. Generations can consume quota.

| Purchase platform                                                                                                                  | Provider ID                         | Example model                             | Key                    |
| ---------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------- | ----------------------------------------- | ---------------------- |
| [Kimi Code China](https://www.kimi.com/code/docs/kimi-code/models.html)                                                            | `kimi-code-cn`                      | `k3.2-flash`                              | Kimi Code              |
| [Kimi Code overseas](https://www.kimi.com/code/docs/kimi-code/models.html)                                                         | `kimi-code-global`                  | `k3.1-pro`                                | Kimi Code              |
| [OpenCode Go](https://opencode.ai/docs/console/go)                                                                                 | `opencode-go`                       | `glm-5.4`                                 | Go-enabled workspace   |
| [Alibaba Cloud Model Studio](https://help.aliyun.com/zh/model-studio/more-tools)                                                   | `alibaba-token-plan-cn`             | `qwen3.8-flash`                           | `sk-sp-`               |
| [Qianwen](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions)                                            | `qwen-token-plan-cn`                | `qwen4-max`                               | `sk-sp-`               |
| [QwenCloud](https://docs.qwencloud.com/developer-guides/clients-and-developer-tools/other-tools)                                   | `qwen-token-plan-global`            | `deepseek-v4-pro`                         | `sk-sp-`               |
| [Tencent TokenHub China](https://cloud.tencent.com/document/product/1823/130119)                                                   | `tencent-token-plan-cn`             | `hy4-flash`                               | `sk-tp-`               |
| [Tencent TokenHub international](https://www-sg.tencentcloud.com/ind/document/product/1300/81315)                                  | `tencent-token-plan-global`         | `hy4`                                     | `sk-tp-`               |
| [Zhipu GLM Coding Plan](https://docs.bigmodel.cn/cn/coding-plan/tool/others)                                                       | `zhipu-coding-plan`                 | `glm-5.4`                                 | Zhipu Coding Plan      |
| [Z.AI GLM Coding Plan](https://docs.z.ai/devpack/tool/others)                                                                      | `zai-coding-plan`                   | `glm-5.3-flash`                           | Z.AI Coding Plan       |
| [Xiaomi MiMo China](https://mimo.mi.com/docs/zh-CN/tokenplan/Token%20Plan/quick-access)                                            | `xiaomi-token-plan-cn`              | `mimo-v2.6-pro`                           | `tp-` or `ttp-`        |
| [Xiaomi MiMo Singapore](https://mimo.mi.com/docs/zh-CN/tokenplan/Token%20Plan/quick-access)                                        | `xiaomi-token-plan-sgp`             | `mimo-v2.6-flash`                         | `tp-` or `ttp-`        |
| [Xiaomi MiMo Amsterdam](https://mimo.mi.com/docs/zh-CN/tokenplan/Token%20Plan/quick-access)                                        | `xiaomi-token-plan-ams`             | `mimo-v2.6-pro-ultraspeed`                | `tp-` or `ttp-`        |
| [MiniMax M Plan China](https://platform.minimax.cn/docs/m-plan/quickstart)                                                         | `minimax-m-plan-cn`                 | `MiniMax-M4`                              | `sk-cp-`               |
| [MiniMax M Plan global](https://platform.minimax.io/docs/m-plan/quickstart)                                                        | `minimax-m-plan-global`             | `MiniMax-M3.1-Flash`                      | `sk-cp-`               |
| [StepFun Step Plan China](https://platform.stepfun.com/docs/zh/step-plan/integrations/reasoning-api)                               | `stepfun-step-plan-cn`              | `step-5`                                  | Step API key           |
| [StepFun Step Plan global](https://platform.stepfun.ai/docs/en/step-plan/integrations/reasoning-api)                               | `stepfun-step-plan-global`          | `step-3.7-flash`                          | Step API key           |
| [SCNet Token Plan](https://www.scnet.cn/ac/openapi/doc/2.0/moduleapi/plans/token-plan.html)                                        | `scnet-token-plan`                  | `DeepSeek-V4.1-Flash`                     | `sk-tp-`               |
| [Volcengine Ark Coding Plan](https://docs.volcengine.com/docs/ark/coding-plan-personal-faq?lang=zh)                                | `volcengine-coding-plan`            | `glm-5.4`                                 | Plan key               |
| [Umans Coding Plan](https://app.umans.ai/offers/code/docs)                                                                         | `umans-coding-plan`                 | `umans-glm-5.4`                           | Plan key               |
| [Moore Threads KUAE Coding Plan](https://docs.mthreads.com/kuaecloud/kuaecloud-doc-online/coding_plan/tools_config/)               | `kuae-coding-plan`                  | `GLM-4.7`                                 | Plan key               |
| [Volcengine Ark Agent Plan](https://docs.volcengine.com/docs/ark/agent-plan-personal-other-tools?lang=zh)                          | `volcengine-agent-plan`             | `doubao-seed-evolving`                    | Plan key               |
| [BytePlus ModelArk Agent Plan](https://docs.byteplus.com/en/docs/modelark/agent-plan-personal-other-tools)                         | `byteplus-agent-plan`               | `dola-seed-2.1-turbo`                     | Plan key               |
| [BytePlus ModelArk Coding Plan](https://docs.byteplus.com/en/docs/modelark/coding-plan-personal-ai-other-tools)                    | `byteplus-coding-plan`              | `dola-seed-2.0-pro`                       | Plan key               |
| [Baidu Qianfan Token Plan (Personal)](https://cloud.baidu.com/doc/qianfan/s/jmrad57oj?tab=guide)                                   | `baidu-token-plan-personal`         | `deepseek-v4-pro`                         | Plan key               |
| [Baidu Qianfan Token Plan (Team)](https://cloud.baidu.com/doc/qianfan/s/ymq8wwch2)                                                 | `baidu-token-plan-team`             | `deepseek-v4.1-flash-1017`                | Plan key               |
| [Tencent TokenHub Enterprise (CN)](https://cloud.tencent.com/document/product/1823/130660)                                         | `tencent-token-plan-enterprise-cn`  | `auto`                                    | Enterprise grant       |
| [Tencent TokenHub Enterprise (Singapore)](https://cloud.tencent.com/document/product/1823/130660)                                  | `tencent-token-plan-enterprise-sgp` | `auto`                                    | Enterprise grant       |
| [Huawei Cloud MaaS Token Plan](https://support.huaweicloud.com/price-maas/price-maas-0035.html)                                    | `huawei-token-plan`                 | `tokenplan`                               | Plan key               |
| [iFLYTEK Astron Coding Plan](https://maas.xfyun.cn/doc/guide/5%E3%80%81%E5%A5%97%E9%A4%90%E8%AE%A2%E9%98%85/5.1%20Codingplan.html) | `iflytek-coding-plan`               | `xsparkx2agent`                           | Plan key               |
| [CompShare Coding Plan](https://www.compshare.cn/coding-plan)                                                                      | `compshare-coding-plan`             | `deepseek-v4-flash`                       | Plan key               |
| [Synthetic](https://dev.synthetic.new/docs/api/overview)                                                                           | `synthetic`                         | `hf:deepseek-ai/DeepSeek-V4.1-Flash-1214` | Synthetic subscription |
| [NanoGPT Pro](https://docs.nano-gpt.com/introduction)                                                                              | `nanogpt-pro`                       | `z-ai/glm-5.3`                            | Subscription only      |
| [Poe](https://creator.poe.com/docs/external-applications/openai-compatible-api)                                                    | `poe`                               | `GPT-5.4`                                 | Poe points             |
| [Ollama Cloud](https://ollama.com/blog/transparent-pricing)                                                                        | `ollama-cloud`                      | `gemma4:31b`                              | Ollama cloud credits   |
| [Alibaba Cloud Coding Plan (CN, legacy)](https://help.aliyun.com/zh/model-studio/coding-plan)                                      | `alibaba-coding-plan-cn`            | `qwen3.7-plus`                            | `sk-sp-`               |
| [Alibaba Cloud Coding Plan (Global, legacy)](https://www.alibabacloud.com/help/en/model-studio/coding-plan)                        | `alibaba-coding-plan-global`        | `qwen3.7-plus`                            | `sk-sp-`               |
| [Tencent Coding Plan (legacy)](https://cloud.tencent.com/document/product/1772/128947)                                             | `tencent-coding-plan`               | `tc-code-latest`                          | `sk-sp-`               |
| [JD Cloud JoyBuilder Token Plan (Personal)](https://docs.jdcloud.com/cn/jdaip/tool-setup)                                          | `jdcloud-token-plan-personal`       | `maas-token-latest`                       | `pk-`                  |
| [JD Cloud JoyBuilder Token Plan (Team)](https://docs.jdcloud.com/cn/jdaip/tool-setup)                                              | `jdcloud-token-plan-team`           | `maas-token-latest`                       | `pk-`                  |

The [catalog](backend/main.go) binds each provider to a fixed HTTPS endpoint and
separate credentials. Some issuers share a URL across key types. The local list is a curated subset. Each issuer controls model
and context permissions. The two Kimi Code models support images and
`low`, `high` and `max` reasoning effort with a default of `high`. The Pro
context limit varies by tier. TokenHub China General and Hy share a
personal key. Choose `hy4` or `hy4-flash` with an Hy-only plan.

- Both GLM plans expose `glm-5.4`, `glm-5.3` and `glm-5.3-flash`. GLM-5.4
  accepts `low`, `high` and `max` effort on [Zhipu](https://docs.bigmodel.cn/cn/coding-plan/latest-model)
  and [Z.AI](https://docs.z.ai/devpack/latest-model).
- Select the MiMo cluster shown in the account console. The three clusters
  offer the same [Pro, Flash and UltraSpeed models](https://mimo.mi.com/docs/zh-CN/quick-start/faq/token-plan/Usage%26Quota).
- MiniMax uses the case-sensitive IDs `MiniMax-M4`, `MiniMax-M3.1-Flash`
  and `DeepSeek-Flash`. It uses Scope's Messages transport to preserve signed
  thinking across tool calls. Other key-based plans use Scope Chat Completions.
- Step Plan includes `step-5`, `step-3.7-flash`, `step-3.5-flash-2603`,
  `step-3.5-flash` and `deepseek-v4.1-flash`. The DeepSeek allowance is
  limited to 10% of monthly Step Plan Credits. [Step Router V1 was retired](https://platform.stepfun.com/docs/zh/announcements/step-router-v1-retirement).

- Keep Ark Coding and Agent Plan keys separate. For TokenHub Enterprise,
  use the endpoint assigned to the seat. The `auto` router respects the
  models authorized by the account administrator.
- Use legacy Alibaba Cloud and Tencent Coding Plan entries only for existing
  eligible subscriptions. They never migrate keys to newer Token Plan entries.
  Check that your plan permits Flame as an interactive coding tool.
- JD Cloud personal and enterprise seats use separate JoyBuilder keys at the
  same endpoint. SCNet shares an endpoint with metered access and requires
  its plan-specific prefix.

## Connection checks and billing

- **Kimi Code** reads the selected region's `/coding/v1/models`. Use a
  subscription key issued for that region. Moonshot API credentials are separate.
- **OpenCode Go** reads `/inference/go/v1/usage` because the
  [model list](https://opencode.ai/docs/console/api/models) is public.
  A rejected key, missing Go access and a limit reached in any of the
  five-hour, weekly or monthly windows have distinct results. **Turn off
  Use balance in the OpenCode Console to prevent overage charges.** Go Teams
  enables it by default. A connection test is a point-in-time check and
  cannot change workspace billing settings.
- **Xiaomi MiMo** checks [personal quota](https://mimo.mi.com/docs/zh-CN/api/asset/credits-get)
  at `/v1/platform/token_plan` on the selected cluster. Zero remaining credits
  returns `quotaExhausted`. Team keys (`ttp-`) skip this personal endpoint.
- **MiniMax M Plan** reads `/backend/account/token_plan/remains_percent` on
  the selected host. Only weekly exhaustion affects every model. M4 and
  DeepSeek can still run after the five-hour quota runs out. **MiniMax can
  deduct purchased Credits after included quota is exhausted.** Check
  [China](https://platform.minimax.cn/docs/m-plan/usage-rules) or
  [global usage rules](https://platform.minimax.io/docs/m-plan/usage-rules)
  before generating.
- **Synthetic** checks [subscription quotas](https://dev.synthetic.new/docs/synthetic/quotas)
  before each generation. Missing or exhausted allowances block dispatch.
- **NanoGPT Pro** requires a **Subscription only** key. Flame checks
  [billing routing](https://docs.nano-gpt.com/api-reference/endpoint/subscription-usage)
  before each generation. A key that permits spending the paid balance,
  an unknown quota or a non-subscription recommendation blocks dispatch.
- **Poe** checks the [combined point balance](https://creator.poe.com/api-reference/getCurrentBalance).
  Purchases and plan points count together. **Ollama Cloud** can consume
  paid credits. Check your account's billing settings for both services.
- **Other key-based entries**, including **MiMo teams**, return
  `unsupported` on Test without a remote request. The key
  stays saved. Check your tier and model permissions in the issuer's console.
  For all plans with a listed prefix, the SDK rejects other key types before
  making a check or opening a model client.

Connection tests never send a generation. The plugin identifies itself as
Flame and records token usage without assigning a pay-as-you-go price.
Flame does not retry on another region or provider. Issuers control
overage charges and the final eligibility of each request.

Respect the issuer's usage rules, including [Kimi's personal-use policy](https://www.kimi.com/code/docs/kimi-code/community-guidelines.html)
and [QwenCloud's interactive-use policy](https://docs.qwencloud.com/token-plan/token-plan-permissions-and-usage).
Runtime rejects automated goals,
plugin-initiated runs, independent model calls and utility work. Configure a
separate eligible provider for utility tasks. Direct clients must also respect
these limits. A script accessing the same public API as an interactive client
cannot always be distinguished from a person.

## Development and upgrades

Runtime owns the saved provider connections. The adapter builds a Scope client
for each exchange. A waiting Run uses the current provider and credentials when
it resumes. The private `coding-plan.db` stores account command receipts.
Protect the data directory, including the separate `chatgpt.json` token file.
Update Runtime, adapters and Model settings together.

Run `go generate ./plugins/coding-plan/backend` from the repository root after
changing the catalog and `go generate ./plugins/coding-plan/internal/account`
after changing the account contract. The offline Runtime test installs the adapter with a
test-only loopback transport and exercises credential checks, model admission,
streaming, tool replies and restart using synthetic credentials. A local issuer
tests sign-in, signed identity checks, refresh rotation and revocation.

```sh
TMPDIR=/tmp go test ./runtime/internal/bootstrap -run 'Test(KimiCode|CodingPlan)'
```
