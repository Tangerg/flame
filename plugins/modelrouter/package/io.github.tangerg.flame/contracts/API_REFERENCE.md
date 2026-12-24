# `flame.model-router.v1`

Contract digest: `c3a4c93ba94681cb02e45c7a4be845dd11d023b7b972a9670773667de96e3d3a`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.model-router/get-policy.v1` | query | installation | Inspect the private routing policy and revision before editing. |
| `flame.model-router/replace-policy.v1` | command | installation | Replace the routing policy at the inspected revision. Each use has at most one exact target and an optional caller-envelope ceiling. |
