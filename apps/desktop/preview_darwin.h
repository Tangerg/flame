#pragma once

typedef enum {
    FlamePreviewOK,
    FlamePreviewMissing,
    FlamePreviewDenied,
    FlamePreviewUnavailable,
} FlamePreviewResult;

FlamePreviewResult flamePreview(void *, const char *, const char *, const char *,
                                double, double, double, double);
