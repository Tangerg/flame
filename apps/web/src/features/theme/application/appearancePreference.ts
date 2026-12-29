import type { AppearanceEdit, AppearancePreference } from "@/features/theme/kit/appearance";
export interface AppearancePreferencePort {
  read(): AppearancePreference;
  edit(): AppearanceEdit;
  subscribe(
    listener: (next: AppearancePreference, previous: AppearancePreference) => void,
  ): () => void;
}
