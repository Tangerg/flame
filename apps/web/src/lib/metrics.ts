import type { SessionEvent } from "@flame/runtime-client";

import { type Counter, type Histogram, type Meter } from "@opentelemetry/api";
interface Instruments {
  projection: Histogram;
  mermaid: Histogram;
  events: Counter;
}

let inst: Instruments | null = null;

export function bindMetricInstruments(meter: Meter): () => void {
  const instruments: Instruments = {
    projection: meter.createHistogram("flame.session.projection.duration", {
      description: "Time spent projecting a committed Session snapshot",
      unit: "ms",
    }),
    mermaid: meter.createHistogram("flame.mermaid.render.duration", {
      description: "Time spent rendering one mermaid diagram",
      unit: "ms",
    }),
    events: meter.createCounter("flame.session.event.count", {
      description: "Session notifications delivered to active views",
    }),
  };
  inst = instruments;
  return () => {
    if (inst === instruments) inst = null;
  };
}

export function recordSessionEvent(eventType: keyof SessionEvent): void {
  inst?.events.add(1, { eventType });
}

export function measureSessionProjection<T>(project: () => T): T {
  if (!inst) return project();
  const start = performance.now();
  try {
    return project();
  } finally {
    inst.projection.record(performance.now() - start);
  }
}

export function measureMermaidRender(ms: number): void {
  inst?.mermaid.record(ms);
}
