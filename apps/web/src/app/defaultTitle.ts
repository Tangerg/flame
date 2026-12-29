import { definePlugin } from "@/extensions/definePlugin";
import { WINDOW } from "@/features/shell/public/window";
import { PRODUCT_NAME } from "./product";
export const defaultTitle = definePlugin({
  name: "flame.builtin.default-title",
  requires: { window: WINDOW },
  setup(ctx) {
    ctx.dependencies.window.setTitle(PRODUCT_NAME);
  },
});
