import path from "node:path";
import profile from "@flame/component-sdk/profile" with { type: "json" };
import { defaultClientConditions } from "vite";
import stylex from "@stylexjs/unplugin";

/**
 * One transform owns both generated class names and their CSS. App, visual
 * fixtures and tests share its resolution policy so theme identities cannot drift.
 */
export const STYLEX_CONDITIONS = ["stylex", ...defaultClientConditions];

const root = path.resolve(import.meta.dirname);

// Without targets the styles are lowered for old browsers, which lose `:dir()` on the way.
const targets = Object.fromEntries(
  profile.browserTargets.map((target) => {
    const [, browser, version] = /^([a-z]+)(\d+)$/.exec(target);
    return [browser, Number(version) << 16];
  }),
);
const options = {
  dev: false,
  runtimeInjection: false,
  useCSSLayers: false,
  lightningcssOptions: { minify: true, targets },
  unstable_moduleResolution: { type: "commonJS", rootDir: root },
  aliases: { "@/*": [path.resolve(root, "src", "*")] },
};

export function stylexPlugin() {
  const plugin = stylex.vite(options);
  if (typeof plugin.__stylexCollectCss !== "function") {
    throw new Error("stylex CSS collector is unavailable");
  }
  let config;
  let stylesheet;
  return {
    ...plugin,
    config(...args) {
      const overrides = plugin.config.call(this, ...args);
      // StyleX loads imports during the crawl. Waiting for the crawl to publish
      // prebundled imports would leave each side waiting for the other.
      return {
        ...overrides,
        optimizeDeps: { ...overrides?.optimizeDeps, holdUntilCrawlEnd: false },
      };
    },
    configResolved(value) {
      plugin.configResolved?.(value);
      config = value;
    },
    renderStart() {
      stylesheet = undefined;
      const css = plugin.__stylexCollectCss();
      if (css) stylesheet = this.emitFile({ type: "asset", name: "stylex.css", source: css });
    },
    // The upstream generate/write hooks rewrite an already-named CSS asset and
    // its referring JS. Emit complete CSS before hashing instead.
    generateBundle: undefined,
    writeBundle: undefined,
    transformIndexHtml: {
      order: "post",
      handler(html, context) {
        if (config.command !== "build") {
          return [
            // Vite injects imported document CSS after loading the development entry.
            { tag: "style", children: "@layer theme, base, components;", injectTo: "head-prepend" },
            ...(plugin.transformIndexHtml?.(html, context) ?? []),
          ];
        }
        if (!stylesheet) return;
        const asset = Object.values(context.bundle).find(
          (file) => file.type === "asset" && file.names.includes("stylex.css"),
        );
        if (!asset) throw new Error("extracted StyleX stylesheet was not emitted");
        return [
          {
            tag: "link",
            attrs: {
              rel: "stylesheet",
              href: `${config.base}${asset.fileName}`,
              ...(config.html.cspNonce ? { nonce: config.html.cspNonce } : {}),
            },
            injectTo: "head",
          },
        ];
      },
    },
  };
}

// Tests compile styles without starting a browser CSS/HMR server lifetime.
export function stylexTransform() {
  return stylex.rolldown(options);
}
