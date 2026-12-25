# `flame.skills.v1`

Contract digest: `d6c5eb7e63aad0a88e335af602bea55272c021370a8f5cec37a5f8fa5eb37dd8`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.skills/approve.v1` | command | installation | Record a person's approval of an open review. The caller alone publishes the approved draft. |
| `flame.skills/discover.v1` | query | installation | Choose which offered source supplies each Skill. |
| `flame.skills/propose.v2` | command | installation | Open a review of a draft under its originating command. It replaces the open review of the same skill in the same library. |
| `flame.skills/reject.v1` | command | installation | Record a person's rejection of an open review. |
| `flame.skills/review.v2` | query | installation | Read one review with its complete draft and the decision made on it. |
| `flame.skills/reviews.v2` | query | installation | List the reviews of the user's library and of one repository, including the decided ones. |
