import { createHighlighter, disposeHighlighter } from "@pierre/diffs";
import { WorkerPoolManager } from "@pierre/diffs/worker";
import workerSource from "@pierre/diffs/worker/worker-portable.js?raw";
import { Activity, useLayoutEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { createFlameClient } from "@flame/runtime-client";
import { createMemoryTransport } from "@flame/runtime-client/testing";
import type { SessionComponentContext, ComponentDefinition } from "@flame/component-sdk";
import {
  Button,
  CodeBody,
  ContentVisibility,
  ReadingList,
  type ReadingListHandle,
} from "@flame/ui";
import {
  review,
  plans,
  teams,
  samples,
  coverage,
  reference,
  calendar,
  signed,
  inspection,
  plot,
  intervals,
  precision,
  diagram,
  geometry,
  bearings,
  fares,
  decimal,
  journey,
  trail,
  gears,
  stations,
  sweep,
  binary,
  expansion,
  orbit,
  comparison,
  images,
  monthly,
  sources,
  shares,
  allocation,
  routes,
  budget,
  tasks,
  local,
  streamingEdits,
  streamingRows,
  streamingFlow,
  streamingReadings,
  messageOnly,
  registration,
  forms,
  pickup,
  choices,
  numbers,
  scopes,
} from "./scenarios/genuiReport";
import { recordedImageTransport } from "./scenarios/genuiImages";
import { reportInteraction } from "./scenarios/genuiInteraction";
import { createLabEnvironment } from "./environment";
import { FIXTURE_DEFAULT_LOCALE, readAppearance } from "./address";
import "@flame/ui/styles.css";
import "@/styles/globals.css";
const definition = Object.values(
  import.meta.glob<{ GenUIBlock: ComponentDefinition<unknown, unknown, SessionComponentContext> }>(
    "../../../plugins/genui/package/io.github.tangerg.flame/components/component.js",
    { eager: true },
  ),
)[0]!.GenUIBlock;
const lifetime = new AbortController();

const query = new URLSearchParams(window.location.search);
const scenario = query.get("scenario");
const streaming = scenario === "stream" || query.has("stream");
const runtime = createFlameClient(
  scenario === "images" ? await recordedImageTransport() : createMemoryTransport(),
);
const component = {
  installationId: "fixture-genui",
  release: "a".repeat(64),
  componentId: "express",
};
const GenUI = definition.create({ runtimeIdentity: runtime, component, signal: lifetime.signal });
const examples: Record<string, string> = {
  sources,
  plans,
  teams,
  samples,
  coverage,
  reference,
  calendar,
  signed,
  inspection,
  "invalid-button":
    'root = Button(result,action=Event("followup", userMessage="No"))\nresult = Metric("Never submit while copying",5)',
  "invalid-button-group": 'root = ButtonGroup([caption],"Actions")\ncaption = Text("Not a button")',
  "invalid-drawing":
    'root = Slider("Volume",0,10,$/draft/n,diagram=other,handle={axis:"x",x:0,y:20,scale:2})\n$/draft/n = 1\nother = Text("Not a diagram")',
  "invalid-followup": 'root = Button(Text("Send"),action=Event("followup",{note:"No message"}))',
  "invalid-context":
    'root = Button(Text("Send"),action=Event("followup",{message:"Hidden"},userMessage="Continue"))',
  "invalid-reset": "root = Text(resetDraft())",
  "invalid-track":
    'root = Slider("Coincident", -1, 1, $/draft/x, steps=2, diagram=drawing, handle={axis:"x",start:40,end:40,y:10})\n$/draft/x = 0\ndrawing = Diagram("Coincident",80,20,[{kind:"point",x:40,y:10}])',
  "invalid-reference":
    'root = Plot("Both choices","time",[{kind:"line",field:"cost",label:"Cost"}],$/data/items,referenceX=0,selection={field:"time",value:$/draft/time})\n$/data/items = [{time:0,cost:10}]\n$/draft/time = 0',
  "invalid-width":
    'root = Metric("Total",aggregate(records($/data/items,["name","kg"]),"sum","kg"),"kg")\n$/data/items = [["A",10],["B"]]',
  "invalid-rows": 'root = DataTable("Values",[{field:"v",label:"Value"}],[{v:1}, 2])',
  "invalid-calculation":
    'root = DataTable("Prices", [{field:"price",label:"Price"}], derive($/data/rows,"price","add",{field:"price"},1))\n$/data/rows = [{price:12}]',
  "invalid-shadow":
    'root = Column([lowest])\n$/draft/qty = 5\npayg = multiply(4,$/draft/qty)\nlowest = min(payg,18)\nlowest = Metric("Lowest total",lowest,"USD")',
  "invalid-syntax": 'root = Text("Missing quote)',
  "invalid-catalog": 'root = UnknownWidget("Example")',
  "invalid-limit": 'root = Text("' + " ".repeat(1025) + '")',
  "invalid-sampling":
    'root = Plot("Excessive sample count", "value", [{kind:"line",field:"value",label:"Units"}], sequence(0,1000000))',
  plot,
  intervals,
  precision,
  comparison,
  diagram,
  geometry,
  bearings,
  fares,
  decimal,
  journey,
  trail,
  gears,
  stations,
  sweep,
  binary,
  expansion,
  orbit,
  images,
  "invalid-flow":
    'root = Flow("Stages",[{label:"Open"},{label:"Review"}],$/data/step)\n$/data/step = 1',
  "invalid-radius": 'root = Diagram("Arc",160,96,[{kind:"arc",x:80,y:48,r:{x:64},start:0,end:90}])',
  "invalid-preview":
    'root = UnknownWidget("Example")\n$/data/message = "The rejected preview must keep its source private until the reply stops or the whole block arrives."',
  "invalid-instances":
    'root = Diagram("Duplicate keys",120,100,[{kind:"repeat",rows:[{x:25,id:"a"},{x:90,id:"a"}],xField:"x",keyField:"id",labelField:"id",shapes:[{kind:"circle",x:0,y:50,r:14}]}],selection={value:$/draft/id})\n$/draft/id = "a"',
  "invalid-repeat":
    'root = Diagram("Repeated identity",120,100,[{kind:"repeat",rows:sequence(1,3),xField:"value",shapes:[{kind:"point",x:30,y:32,key:"one",label:"One"}]}],selection={value:$/draft/key})\n$/draft/key = "one"',
  "invalid-group":
    'root = Diagram("Nested button",120,100,[{kind:"group",key:"a",label:"A",shapes:[{kind:"point",x:60,y:50,key:"b",label:"B"}]}],selection={value:$/draft/key})\n$/draft/key = "a"',
  "invalid-shape": 'root = Diagram("Raw path",120,100,[{kind:"path",d:"M0 0 L20 30"}])',
  "invalid-rotation":
    'root = Diagram("No scale",120,100,[{kind:"group",scale:0,shapes:[{kind:"circle",x:50,y:50,r:8}]}])',
  "invalid-format": 'root = Text(formatString($/data/answer))\n$/data/answer = "Not a template"',
  "invalid-diagram":
    'root = Diagram("Locked", 100, 80, [{kind:"point",x:10,y:10,key:"a",label:"A"}], {value:$/data/key})',
  "invalid-row-binding":
    'root = Plot("Invalid binding", "value", [{kind:"line",field:"y",label:"Curve"}], $/data/points)\n$/data/points = derive(sequence(-4,4),"y","power",{field:"value"},2)',
  "invalid-result":
    'root = OperationResult("op_0123456789abcdef",note)\nnote = Text("Unavailable")',
  "invalid-handle":
    'root = Slider("Outside", 0, 120, $/draft/x, steps=12, diagram=drawing, handle={axis:"x",x:0,y:50})\n$/draft/x = 5\ndrawing = Diagram("Outside",100,100,[{kind:"point",x:50,y:50}])',
  "invalid-axis":
    'root = Plot("Bad date", "day", [{kind:"line",field:"v",label:"Value"}], [{day:"2026-02-30",v:3}], "time")',
  data: monthly,
  shares,
  allocation,
  routes,
  budget,
  tasks,
  "invalid-list":
    'root = Column([items, addRow])\n$/draft/items = []\nitems = List(_template($/draft/items, item))\nitem = TextField("Reserved key", $id)\naddRow = Button(name, _, append("/draft/items", {label:"Test"}))\nname = Text("Add")',
  "invalid-keys":
    'root = Button(name, _, remove("/draft/items", "a"))\n$/draft/items = [{id:"a"}, {id:"a"}]\nname = Text("Delete")',
  local,
  "message-only": messageOnly,
  registration,
  forms,
  pickup,
  choices,
  numbers,
  scopes,
  stream: local,
  "stream-flow": streamingFlow,
  "stream-readings": streamingReadings,
  "stream-rows":
    streamingRows +
    '$/draft/items = [{id:"west",name:"West",qty:3,done:false},{id:"north",name:"Updated",qty:4,done:false}]\n',
  "stream-duplicate":
    streamingRows +
    '$/draft/items = [{id:"north",name:"West",qty:3,done:false},{id:"north",name:"Updated",qty:4,done:false}]\n',
  "stream-removed": streamingRows + '$/draft/items = [{id:"west",name:"West",qty:3,done:false}]\n',
  "stream-unkeyed":
    'root = List(_template($/draft/items, item))\n$/draft/items = [{name:"First"},{name:"Second"}]\nitem = TextField("Item",$name)\n$/draft/items = [{name:"Other"}]\n',
  "stream-invalid-tail": streamingEdits + 'note2 = Text("Discard the incomplete line',
  "stream-edits": streamingEdits,
  "stream-invalid": streamingEdits + 'extra = Text("Unreachable")\n',
  "stream-conflict": streamingEdits + '$/draft/seats = [{name:"Not a count"}]\n',
  "invalid-date": "root = DateTimeInput($/draft/start, false, false)",
  "invalid-slider": 'root = Slider("Volume", 1, 1, $/draft/volume)\n$/draft/volume = 1',
  "invalid-secret": 'root = TextField("Invalid field", $/draft/value, _, "obscured")',
  invalid: 'root = TextField("Forbidden", $/data/title)',
  "invalid-action":
    'root = Button(label, _, setValue("/data/operations", "forbidden"))\nlabel = Text("Invalid action")',
  "invalid-template":
    'root = List(_template($/data/items, item))\n$/data/items = [{label:"Locked", value:true}]\nitem = CheckBox($label,$value)',
};
const text =
  scenario && Object.hasOwn(examples, scenario)
    ? examples[scenario]!
    : review(scenario === "validation");
const blockId = "original-block";
const interaction = reportInteraction(
  blockId,
  query.get("receipt"),
  lifetime.signal,
  (submission) => {
    document.querySelector("[data-submission]")!.textContent = JSON.stringify(submission);
  },
);
const identity = Object.freeze({});
const appearance = {
  ...readAppearance(query),
  locale: query.get("locale") ?? FIXTURE_DEFAULT_LOCALE,
};
const environment = await createLabEnvironment(appearance);
type Arrival = { length: number; status: "running" | "complete" | "incomplete" };
function Document({
  arrival,
  setArrival,
}: {
  arrival: Arrival;
  setArrival: (next: Arrival) => void;
}) {
  const { length, status } = arrival;
  const running = status === "running";
  const closed = length === text.length;
  const lineEnd = query.has("lines") ? text.indexOf("\n", length) : -1;
  const next = lineEnd < 0 ? Math.min(length + 100, text.length) : lineEnd + 1;
  const [context, setContext] = useState<SessionComponentContext>();
  useLayoutEffect(() => {
    // Each Activity activation captures fresh capabilities, just like an installed component.
    const owner = new AbortController();
    setContext({
      component,
      runtime,
      runtimeIdentity: runtime,
      signal: owner.signal,
      sessionId: "original-session",
      historyId: "original-history",
      message: {
        sessionId: "original-session",
        historyId: "original-history",
        runId: "original-run",
        itemId: "original-item",
        role: "assistant",
      },
      interaction,
      track: (operation) => operation(owner.signal),
      saveFile: async () => "requested",
      registerCommand() {
        throw new Error("unexpected command registration");
      },
      registerComposerSlashCommand() {
        throw new Error("unexpected command registration");
      },
      compose: () => null,
    });
    return () => owner.abort();
  }, []);
  if (!context || context.signal.aborted) return null;
  return (
    <>
      {streaming && (
        <>
          <Button
            onClick={() => setArrival({ length: next, status })}
            disabled={!running || closed}
          >
            Next chunk
          </Button>
          <Button
            onClick={() => setArrival({ length: text.length, status })}
            disabled={!running || closed}
          >
            Close block
          </Button>
          <Button
            onClick={() => setArrival({ length: text.length, status: "complete" })}
            disabled={!running}
          >
            Finish
          </Button>
          <Button onClick={() => setArrival({ length, status: "incomplete" })} disabled={!running}>
            Stop reply
          </Button>
          <Button onClick={() => setArrival({ length: 0, status: "running" })}>Replay</Button>
        </>
      )}
      <GenUI
        context={context}
        locale={appearance.locale}
        input={{
          id: blockId,
          identity,
          language: "a2ui",
          text: text.slice(0, length),
          status: scenario === "interrupted" ? "incomplete" : status,
          closed: closed && scenario !== "interrupted",
        }}
      />
    </>
  );
}
async function highlightsProbe(worker: boolean): Promise<string> {
  try {
    if (!worker) {
      try {
        const highlighter = await createHighlighter("highlights");
        highlighter.dispose();
      } finally {
        await disposeHighlighter();
      }
    } else {
      const pool = new WorkerPoolManager(
        {
          poolSize: 1,
          workerFactory: () => {
            const url = URL.createObjectURL(new Blob([workerSource], { type: "text/javascript" }));
            try {
              return new Worker(url, { type: "module" });
            } finally {
              URL.revokeObjectURL(url);
            }
          },
        },
        { preferredHighlighter: "highlights", theme: "pierre-dark" },
      );
      try {
        await pool.primeFileHighlightCache({
          name: "probe.ts",
          contents: "const exact = 42;",
          lang: "typescript",
          cacheKey: "csp-highlights-probe",
        });
      } finally {
        pool.terminate();
      }
    }
    return "unexpected success";
  } catch (error) {
    return "blocked: " + String(error);
  }
}
function Fixture() {
  const [arrival, setArrival] = useState<Arrival>(
    streaming ? { length: 0, status: "running" } : { length: text.length, status: "complete" },
  );
  const ref = useRef<ReadingListHandle>(null);
  const [growth, setGrowth] = useState(0);
  const [visible, setVisible] = useState(true);
  const [prepended, setPrepended] = useState(false);
  const [code, setCode] = useState(false);
  const [motion, setMotion] = useState(appearance.motion);
  const [probes, setProbes] = useState<readonly string[]>([]);
  const rows = [
    ...(prepended ? ["prepended"] : []),
    ...Array.from({ length: 120 }, (_, index) => String(index)),
  ];
  return (
    <main style={{ height: "100dvh", display: "flex", flexDirection: "column" }}>
      <nav aria-label="Acceptance controls">
        <Button
          onClick={() => {
            void Promise.all([highlightsProbe(false), highlightsProbe(true)]).then(setProbes);
          }}
          variant="ghost"
        >
          Probe Highlights
        </Button>
        <Button onClick={() => setCode(true)} variant="ghost">
          Render code
        </Button>
        <Button
          onClick={() =>
            void ref.current?.scrollToKey({ key: "70", viewPosition: 0.5, animated: false })
          }
          variant="ghost"
        >
          Show interface
        </Button>
        <Button
          onClick={() => void ref.current?.scrollToKey({ key: "0", animated: false })}
          variant="ghost"
        >
          Show start
        </Button>
        <Button onClick={() => setGrowth((value) => value + 1)} variant="ghost">
          Reflow upper row
        </Button>
        <Button onClick={() => setPrepended(true)} variant="ghost">
          Prepend
        </Button>
        <Button
          variant="ghost"
          onClick={() => {
            const next = motion === "off" ? "full" : "off";
            setMotion(next);
            void environment.update({ ...appearance, motion: next });
          }}
        >
          {motion === "off" ? "Enable motion" : "Disable motion"}
        </Button>
        <Button onClick={() => setVisible((value) => !value)} variant="ghost">
          Toggle activity
        </Button>
      </nav>
      <output data-highlights aria-label="Highlights CSP probes">
        {probes.join("\n")}
      </output>
      <output
        data-submission
        aria-label="Captured submission"
        style={{ overflowWrap: "anywhere", overflowY: "auto", maxHeight: "20dvh", flexShrink: 0 }}
      />
      {code && (
        <CodeBody label="Highlighted code" language="typescript">
          {'const exact = "9007199254740993";'}
        </CodeBody>
      )}
      <ContentVisibility visible={visible}>
        <Activity mode={visible ? "visible" : "hidden"}>
          <ReadingList
            ref={ref}
            label="Acceptance conversation"
            data={rows}
            keyExtractor={(row) => row}
            renderItem={(row) => (
              <article style={{ padding: 16, minHeight: row === "69" ? 96 + growth * 1200 : 96 }}>
                {row === "70" ? (
                  <Document arrival={arrival} setArrival={setArrival} />
                ) : (
                  <p>{`Captured row ${row}`}</p>
                )}
              </article>
            )}
          />
        </Activity>
      </ContentVisibility>
    </main>
  );
}
const root = createRoot(document.getElementById("root")!);
root.render(
  <environment.Wrapper>
    <Fixture />
  </environment.Wrapper>,
);
const dispose = async () => {
  window.removeEventListener("pagehide", dispose);
  lifetime.abort();
  root.unmount();
  await Promise.all([runtime.close(), environment.dispose()]);
};
window.addEventListener("pagehide", dispose, { once: true });
if (import.meta.hot) import.meta.hot.dispose(dispose);
