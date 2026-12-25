# `flame.model-router.v2`

Contract digest: `26a784b45a874452a52cb732af7dca04c344352d7c11a08fbbef93ed7ee99481`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.model-router/get-policy.v2` | query | installation | Inspect the private routing policy and revision before editing. |
| `flame.model-router/replace-policy.v2` | command | installation | Replace the routing policy at the inspected revision. Each use has at most one exact target and an optional ceiling its requests must fit. |
