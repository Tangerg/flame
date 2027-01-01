import type { AppearanceEdit, AppearancePreference } from "@/features/theme/domain/appearance";
export interface AppearancePreferencePort {
  read(): AppearancePreference;
  edit(): AppearanceEdit;
  subscribe(
    listener: (next: AppearancePreference, previous: AppearancePreference) => void,
  ): () => void;
}
