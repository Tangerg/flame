export const FIELD_LIMITS = Object.freeze({
  title: 180,
  resultPreview: 240,
  sourceTitle: 300,
  uri: 2048,
  note: 2000,
  units: 2000,
  reproduction: 12000,
  reviewNotes: 12000,
  // A page of threads stays within one frame at these sizes.
  comment: 2000,
  quote: 500,
  sheetNameCodeUnits: 31,
} as const);

export const LIMITS = Object.freeze({
  fileBytes: 32 * 1024 * 1024,
  chunkBytes: 192 * 1024,
  inputBytes: 2 * 1024 * 1024,
  reportBytes: 1024 * 1024,
  archiveBytes: 512 * 1024 * 1024,
  assessments: 64,
  threadMessages: 32,
  provenanceSources: 64,
  uploads: 8,
  pageSize: 32,
  renderPages: 100,
  renderBytes: 96 * 1024 * 1024,
  processMs: 120000,
  processMemoryBytes: 4 * 1024 * 1024 * 1024,
  processConcurrency: 2,
  processExitMs: 3000,
  processMemorySampleMs: 25,
  outputBytes: 256 * 1024,
  previewPixels: 1600,
  renderTextBytes: 256 * 1024,
  // Running and waiting format operations; each holds its packet until it runs.
  formatOperations: 8,
  formatMs: 60000,
  formatMemoryBytes: 2 * 1024 * 1024 * 1024,
  formatCpuSeconds: 45,
  formatHeapMiB: 256,
  formatOpenFiles: 64,
  previewFileBytes: 4 * 1024 * 1024,
} as const);

/**
 * Model projections never change retained evidence or native transfer limits.
 */
export const MODEL_LIMITS = Object.freeze({
  textBytes: 32 * 1024,
  projectionBytes: 24 * 1024,
  entryBytes: 8 * 1024,
  entries: 20,
  maximumEntries: 32,
  textCharacters: 2048,
  maximumTextCharacters: 4096,
  pathBytes: 2048,
} as const);
