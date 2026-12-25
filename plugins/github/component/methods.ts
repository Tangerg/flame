export const METHODS = {
  links: "flame.github/project-review-links.v1",
  setLinks: "flame.github/set-project-review-links.v1",
  pull: "flame.github/get-pull-request.v1",
  files: "flame.github/list-pull-request-files.v1",
  checkRuns: "flame.github/list-check-runs.v1",
  checkout: "flame.github/checkout-review.v1",
  work: "flame.github/review-work.v1",
  update: "flame.github/update-review-work.v1",
  publish: "flame.github/submit-pull-request-review.v1",
} as const;
