import { createHash, randomBytes } from "node:crypto";
import { readFile, readdir } from "node:fs/promises";
import { extname, join, relative, resolve, sep } from "node:path";
import { parse } from "parse5";
import {
  DOCUMENT_POLICY,
  EMBEDDED_DOCUMENT_POLICY,
  NONCE_PLACEHOLDER,
  REFERRER_POLICY,
  PERMISSIONS_POLICY,
  WEB_POLICY_FILE,
  documentResponse,
} from "./webPolicy.mjs";

const digest = (bytes) => createHash("sha256").update(bytes).digest("hex");
const isPrivate = (name) => name.split("/").some((part) => part.startsWith("."));
const within = (root, name) => {
  const target = resolve(root, name);
  const path = relative(root, target);
  if (path === ".." || path.startsWith(`..${sep}`)) {
    throw new Error("web artifact escapes its root");
  }
  return target;
};

async function* publicAssets(directory) {
  if (!directory) return;
  let entries;
  try {
    entries = await readdir(directory, { withFileTypes: true, recursive: true });
  } catch (error) {
    if (error.code === "ENOENT") return;
    throw error;
  }
  for (const entry of entries) {
    if (entry.isDirectory()) continue;
    const path = join(entry.parentPath, entry.name);
    const fileName = relative(directory, path).split(sep).join("/");
    if (isPrivate(fileName)) continue;
    if (!entry.isFile()) throw new Error(`public web asset is not a regular file: ${fileName}`);
    yield { fileName, source: await readFile(path) };
  }
}

function artifactIdentity(name, bytes, sha256, fingerprint) {
  let document;
  if (name.endsWith(".html")) {
    const html = parse(Buffer.from(bytes).toString("utf8")).childNodes.find(
      (node) => node.tagName === "html",
    );
    const role = html?.attrs.find((attribute) => attribute.name === "data-lab-document")?.value;
    document = role === "component" || role === "fixture" ? "same-origin" : "main";
  }
  return { sha256, fingerprint, document };
}

export function webArtifacts() {
  let config;
  const addressed = new Map();
  const policy = {
    noncePlaceholder: NONCE_PLACEHOLDER,
    documentPolicy: DOCUMENT_POLICY,
    embeddedPolicy: EMBEDDED_DOCUMENT_POLICY,
    referrerPolicy: REFERRER_POLICY,
    permissionsPolicy: PERMISSIONS_POLICY,
  };
  return {
    name: "flame-web-artifact-policy",
    enforce: "post",
    config() {
      return {
        html: { cspNonce: NONCE_PLACEHOLDER },
        build: {
          // Emitting public files here binds each served byte to its manifest entry.
          copyPublicDir: false,
          rolldownOptions: {
            output: {
              assetFileNames(asset) {
                const extension = extname(asset.names[0] ?? "");
                // Vite 8.3.7 removes the first marker from split CSS already in
                // generateBundle's snapshot. Shared CSS is emitted inside that
                // hook and retains its marker. Address those actual final bytes.
                const source =
                  config.build.cssCodeSplit &&
                  extension === ".css" &&
                  typeof asset.source === "string"
                    ? asset.source.replace(/\/\*\$vite\$:\d+\*\//, "")
                    : asset.source;
                const sha256 = digest(source);
                const name = `assets/${sha256}${extension}`;
                addressed.set(name, sha256);
                return name;
              },
            },
          },
        },
      };
    },
    configResolved(value) {
      config = value;
    },
    buildStart() {
      addressed.clear();
    },
    configurePreviewServer(server) {
      const root = resolve(config.root, config.build.outDir);
      server.middlewares.use((request, response, next) => {
        void (async () => {
          const url = new URL(request.url ?? "/", "http://localhost");
          if (request.method !== "GET" && request.method !== "HEAD") return next();
          let name = decodeURIComponent(url.pathname).slice(1);
          if (isPrivate(name)) {
            response.writeHead(404);
            response.end();
            return;
          }
          if (!name || name.endsWith("/")) name += "index.html";
          const manifest = JSON.parse(await readFile(within(root, WEB_POLICY_FILE), "utf8"));
          const { artifacts } = manifest;
          if (!Object.hasOwn(artifacts, name)) {
            if (Object.hasOwn(artifacts, `${name}/index.html`)) {
              name += "/index.html";
            } else if (
              config.appType === "spa" &&
              !extname(name) &&
              request.headers.accept?.includes("text/html") &&
              Object.hasOwn(artifacts, "index.html") &&
              !Object.keys(artifacts).some((file) => file.startsWith(`${name}/`))
            ) {
              name = "index.html";
            } else {
              response.writeHead(404);
              response.end();
              return;
            }
          }
          const file = artifacts[name];
          if (!file.document) return next();
          const bytes = await readFile(within(root, name));
          if (digest(bytes) !== file.sha256) {
            throw new Error("web document differs from its artifact policy");
          }
          const rendered = documentResponse(
            manifest,
            bytes.toString("utf8"),
            randomBytes(24).toString("base64"),
            file.document,
          );
          response.writeHead(200, rendered.headers);
          response.end(request.method === "HEAD" ? undefined : rendered.body);
        })().catch(next);
      });
    },
    generateBundle: {
      order: "post",
      async handler(_output, bundle) {
        const artifacts = Object.create(null);
        for (const file of Object.values(bundle)) {
          if (isPrivate(file.fileName)) continue;
          const bytes = file.type === "chunk" ? file.code : file.source;
          const sha256 = digest(bytes);
          let fingerprint;
          if (
            file.type === "chunk" &&
            typeof file.preliminaryFileName === "string" &&
            /!~\{[A-Za-z0-9_$]{1,17}\}~/.test(file.preliminaryFileName) &&
            file.preliminaryFileName !== file.fileName
          ) {
            fingerprint = "bundler";
          }
          if (addressed.has(file.fileName)) {
            if (addressed.get(file.fileName) !== sha256) {
              throw new Error(
                `content-addressed web asset was changed after naming: ${file.fileName} (named ${addressed.get(file.fileName)}, final ${sha256})`,
              );
            }
            fingerprint = "sha256";
          }
          artifacts[file.fileName] = artifactIdentity(file.fileName, bytes, sha256, fingerprint);
        }
        for await (const { fileName, source } of publicAssets(config.publicDir)) {
          if (Object.hasOwn(artifacts, fileName)) {
            throw new Error(`public web asset conflicts with a bundled artifact: ${fileName}`);
          }
          this.emitFile({ type: "asset", fileName, source });
          artifacts[fileName] = artifactIdentity(fileName, source, digest(source));
        }
        this.emitFile({
          type: "asset",
          fileName: WEB_POLICY_FILE,
          source: JSON.stringify({ ...policy, artifacts }),
        });
      },
    },
  };
}
