import { APP_LAYOUTS, UI_DENSITY_MODES } from "@/features/theme/domain/appearance";

export const LAYOUT_OPTIONS = APP_LAYOUTS.map((layout) => ({
  value: layout,
  label: `settings.layout.${layout}` as const,
}));

export const DENSITY_OPTIONS = UI_DENSITY_MODES.map((mode) => ({
  value: mode,
  label: `settings.density.${mode}` as const,
}));

export const RADIUS_OPTIONS = [
  { value: 0.6, label: "shape.opt.sharp" },
  { value: 1, label: "shape.radius.default" },
  { value: 1.4, label: "shape.opt.soft" },
] as const;

export const MOTION_OPTIONS = [
  { value: 0, label: "shape.opt.off" },
  { value: 0.6, label: "shape.opt.fast" },
  { value: 1, label: "shape.motion.default" },
  { value: 1.5, label: "shape.opt.slow" },
] as const;
