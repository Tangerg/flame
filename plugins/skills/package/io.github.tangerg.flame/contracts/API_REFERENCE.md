# `flame.skill-learning.v2`

Contract digest: `3b377ffe1fff770088c4c6581e8bd82fdc6093b589d86b9b40574e5b6f5bf4ce`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.skill-learning/archive.v2` | query | installation | Return an optional absolute activity cutoff for the supplied observation time. The caller alone admits and commits archival. |
| `flame.skill-learning/mine.v2` | command | installation | Mine a completed Run using bounded collaborators. Open a review of an admitted proposal under this command. |
| `flame.skills/approve.v1` | command | installation | Record a person's approval of an open review. The caller alone publishes the approved draft. |
| `flame.skills/discover.v1` | query | installation | Choose which offered source supplies each Skill. |
| `flame.skills/propose.v1` | command | installation | Open a review of a draft under its originating command. It replaces the open review of the same skill in the same library. |
| `flame.skills/reject.v1` | command | installation | Record a person's rejection of an open review. |
| `flame.skills/review.v1` | query | installation | Read one review with its complete draft and the decision made on it. |
| `flame.skills/reviews.v1` | query | installation | List the reviews of the admitted libraries, including the decided ones. |
