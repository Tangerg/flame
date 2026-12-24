# `flame.guardrails.v1`

Contract digest: `965e74cb9b87cd5cb32cfeb03d3751d1def610cf75ea7b8d9c6d30d608643cd9`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.guardrails/get-policy.v1` | query | installation | Inspect the private policy revision and protected phrase count without returning protected values. |
| `flame.guardrails/replace-policy.v1` | command | installation | Replace exact, case-sensitive protected phrases at the inspected revision. Matching model-visible string fields refuse provider dispatch. |
