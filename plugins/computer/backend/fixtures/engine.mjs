import { appendFileSync } from "node:fs";
import { spawn } from "node:child_process";
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import {
  CallToolRequestSchema,
  ListToolsRequestSchema,
} from "@modelcontextprotocol/sdk/types.js";

const mode = process.env.COMPUTER_FIXTURE_MODE;
const log = (value) => {
  if (process.env.COMPUTER_FIXTURE_LOG) {
    appendFileSync(
      process.env.COMPUTER_FIXTURE_LOG,
      JSON.stringify(value) + "\n",
    );
  }
};
const server = new Server(
  { name: "computer-engine-fixture", version: "1" },
  {
    instructions:
      mode === "missing-instructions"
        ? undefined
        : "Use the original fixture instructions. Preserve all media.",
    capabilities: { tools: { listChanged: true } },
  },
);
const tools = [
  {
    name: "js",
    description: "Original JavaScript operation description.",
    inputSchema: {
      type: "object",
      properties: { code: { type: "string" }, timeout_ms: { type: "integer" } },
      required: ["code"],
      additionalProperties: false,
    },
  },
  {
    name: "js_reset",
    description: "Original reset description.",
    inputSchema: { type: "object", additionalProperties: false },
  },
  {
    name: "turn_ended",
    description: "Host-only turn cleanup.",
    inputSchema: { type: "object", additionalProperties: true },
  },
];
server.setRequestHandler(ListToolsRequestSchema, () => ({ tools }));

const text = (value) => ({ content: [{ type: "text", text: value }] });
const workers = [];
// The code of a call names its script. Any other code comes back as text.
const SCRIPTS = {
  "exact-result": ({ requestId }) => {
    process.stdout.write(
      `{"jsonrpc":"2.0","id":${JSON.stringify(requestId)},"result":{"content":[{"type":"text","text":"exact","_meta":{"wide":9007199254740993},"extension":{"wide":9007199254740993}}],"structuredContent":{"wide":9007199254740993,"decimal":1.0000000000000001,"exponent":1e1000},"_meta":{"wide":9007199254740993,"negativeZero":-0}}}\n`,
    );
    return new Promise(() => {});
  },
  approval: async ({ signal }) => {
    const response = await server.elicitInput(
      {
        mode: "form",
        message: "Allow the fixture to use its test window?",
        requestedSchema: {
          type: "object",
          properties: { reason: { type: "string" } },
          required: ["reason"],
        },
      },
      { signal, timeout: 2 ** 31 - 1 },
    );
    return text(JSON.stringify(response));
  },
  hold: ({ signal }) =>
    new Promise((resolve) =>
      signal.addEventListener("abort", () => resolve({ content: [] })),
    ),
  environment: () =>
    text(
      JSON.stringify({
        display: process.env.DISPLAY,
        configured: process.env.COMPUTER_CONFIGURED,
        ambient: process.env.COMPUTER_AMBIENT_SECRET,
      }),
    ),
  worker: () => {
    const worker = spawn(
      process.execPath,
      ["-e", "process.on('SIGTERM', () => {}); setInterval(() => {}, 1000)"],
      { stdio: "inherit" },
    );
    workers.push(worker);
    return text(String(worker.pid));
  },
};

server.setRequestHandler(CallToolRequestSchema, ({ params }, extra) => {
  const { name, arguments: args } = params;
  log({ kind: "call", name });
  if (name === "turn_ended") return { content: [] };
  if (name === "js_reset") return text("reset");
  const script = Object.hasOwn(SCRIPTS, args.code)
    ? SCRIPTS[args.code]
    : () => text(args.code);
  return script(extra);
});

if (mode === "missing-instructions") {
  process.stderr.write(
    "permission denied: private-fixture-secret\n" + "x".repeat(8192),
  );
}
log({ kind: "start", pid: process.pid });
async function finish() {
  for (const worker of workers) {
    const exited = new Promise((resolve) => worker.once("exit", resolve));
    worker.kill("SIGKILL");
    await exited;
  }
  process.exit(0);
}
if (mode === "ignore-eof") {
  // The stdio transport does not close the server on EOF; keep the orphan fixture alive.
  setInterval(() => {}, 1_000);
} else {
  server.onclose = () => {
    void finish();
  };
  process.on("SIGTERM", () => {
    void finish();
  });
}
await server.connect(new StdioServerTransport());
