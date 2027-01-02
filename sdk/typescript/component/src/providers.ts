import { Server } from "@flame/icons/react";
import type { IconGlyph } from "@flame/ui";
import { createContext, use } from "react";

const NAMES = new Map([
  ["alibaba", "Alibaba"],
  ["alibaba-coding-plan-cn", "Alibaba Cloud Coding Plan (CN, legacy)"],
  ["alibaba-coding-plan-global", "Alibaba Cloud Coding Plan (Global, legacy)"],
  ["alibaba-token-plan-cn", "Alibaba Cloud Token Plan (CN)"],
  ["anthropic", "Anthropic"],
  ["anthropic-compatible", "Anthropic-compatible"],
  ["azureopenai", "Azure OpenAI"],
  ["baidu-token-plan-personal", "Baidu Qianfan Token Plan (Personal)"],
  ["baidu-token-plan-team", "Baidu Qianfan Token Plan (Team)"],
  ["byteplus-agent-plan", "BytePlus ModelArk Agent Plan"],
  ["byteplus-coding-plan", "BytePlus ModelArk Coding Plan"],
  ["chatgpt", "ChatGPT"],
  ["compshare-coding-plan", "CompShare Coding Plan"],
  ["deepseek", "DeepSeek"],
  ["fireworks", "Fireworks"],
  ["google", "Google"],
  ["groq", "Groq"],
  ["huawei-token-plan", "Huawei Cloud MaaS Token Plan"],
  ["huggingface", "Hugging Face"],
  ["iflytek-coding-plan", "iFLYTEK Astron Coding Plan"],
  ["jdcloud-token-plan-personal", "JD Cloud JoyBuilder Token Plan (Personal)"],
  ["jdcloud-token-plan-team", "JD Cloud JoyBuilder Token Plan (Team)"],
  ["kimi-code-cn", "Kimi Code (CN)"],
  ["kimi-code-global", "Kimi Code (Global)"],
  ["kuae-coding-plan", "Moore Threads KUAE Coding Plan"],
  ["minimax", "MiniMax"],
  ["minimax-m-plan-cn", "MiniMax M Plan (CN)"],
  ["minimax-m-plan-global", "MiniMax M Plan (Global)"],
  ["mistral", "Mistral"],
  ["moonshot", "Moonshot"],
  ["nanogpt-pro", "NanoGPT Pro"],
  ["ollama-cloud", "Ollama Cloud"],
  ["openai", "OpenAI"],
  ["openai-compatible", "OpenAI-compatible"],
  ["opencode-go", "OpenCode Go"],
  ["openrouter", "OpenRouter"],
  ["perplexity", "Perplexity"],
  ["poe", "Poe"],
  ["qwen-token-plan-cn", "Qianwen Token Plan (CN)"],
  ["qwen-token-plan-global", "QwenCloud Token Plan (Global)"],
  ["scnet-token-plan", "SCNet Token Plan"],
  ["stepfun-step-plan-cn", "StepFun Step Plan (CN)"],
  ["stepfun-step-plan-global", "StepFun Step Plan (Global)"],
  ["synthetic", "Synthetic"],
  ["tencent-coding-plan", "Tencent Coding Plan (legacy)"],
  ["tencent-token-plan-cn", "Tencent TokenHub Token Plan (CN)"],
  ["tencent-token-plan-enterprise-cn", "Tencent TokenHub Enterprise (CN)"],
  [
    "tencent-token-plan-enterprise-sgp",
    "Tencent TokenHub Enterprise (Singapore)",
  ],
  ["tencent-token-plan-global", "Tencent TokenHub Token Plan (Global)"],
  ["together", "Together"],
  ["umans-coding-plan", "Umans Coding Plan"],
  ["volcengine-agent-plan", "Volcengine Ark Agent Plan"],
  ["volcengine-coding-plan", "Volcengine Ark Coding Plan"],
  ["xai", "xAI"],
  ["xiaomi-token-plan-ams", "Xiaomi MiMo Token Plan (Amsterdam)"],
  ["xiaomi-token-plan-cn", "Xiaomi MiMo Token Plan (CN)"],
  ["xiaomi-token-plan-sgp", "Xiaomi MiMo Token Plan (Singapore)"],
  ["zai-coding-plan", "Z.AI GLM Coding Plan"],
  ["zhipu", "Zhipu"],
  ["zhipu-coding-plan", "Zhipu GLM Coding Plan (CN)"],
]);

export function providerDisplayName(provider: string): string {
  return (
    NAMES.get(provider.toLowerCase()) ??
    provider.charAt(0).toUpperCase() + provider.slice(1)
  );
}

/** The host owns the marks of the providers that it knows. */
export const HostProviderGlyph = createContext<(provider: string) => IconGlyph>(
  () => Server,
);

export function useProviderGlyph(provider: string): IconGlyph {
  return use(HostProviderGlyph)(provider);
}
