const providerNames = new Map([
  ["alibaba", "Alibaba"],
  ["anthropic", "Anthropic"],
  ["anthropic-compatible", "Anthropic-compatible"],
  ["azureopenai", "Azure OpenAI"],
  ["deepseek", "DeepSeek"],
  ["fireworks", "Fireworks"],
  ["google", "Google"],
  ["groq", "Groq"],
  ["huggingface", "Hugging Face"],
  ["minimax", "MiniMax"],
  ["mistral", "Mistral"],
  ["moonshot", "Moonshot"],
  ["openai", "OpenAI"],
  ["openai-compatible", "OpenAI-compatible"],
  ["openrouter", "OpenRouter"],
  ["perplexity", "Perplexity"],
  ["together", "Together"],
  ["xai", "xAI"],
  ["zhipu", "Zhipu"],
]);

export function providerDisplayName(provider: string): string {
  return (
    providerNames.get(provider.toLowerCase()) ??
    provider.charAt(0).toUpperCase() + provider.slice(1)
  );
}
