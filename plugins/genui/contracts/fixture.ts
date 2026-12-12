import { A2UI_VERSION, CATALOG_ID } from "./catalog";

export function interfaceRequest(
  variant: "default" | "validation" = "default",
) {
  const validation = variant === "validation";
  const noteCheck = {
    condition: {
      "@call": "length",
      args: { value: { "@path": "/draft/note" }, min: 6 },
    },
    message: "Enter a review note of at least six characters.",
  };
  const thresholdCheck = {
    condition: {
      "@call": "numeric",
      args: { value: { "@path": "/draft/threshold" }, min: 0.25 },
    },
    message: "Choose a confidence threshold of at least 0.25.",
  };
  const sourceCheck = {
    condition: { "@path": "/draft/reviewedSources" },
    message:
      "Confirm that you reviewed the source documents before submitting this review.",
  };
  return {
    title: "Release review",
    operations: [],
    messages: [
      {
        version: A2UI_VERSION,
        createSurface: {
          surfaceId: "review",
          catalogId: CATALOG_ID,
          sendDataModel: false,
          dataModel: {
            data: { title: "Release 9007199254740993" },
            draft: {
              note: "original",
              portal: validation ? "Original source note" : "",
              threshold: 0.375,
              ...(validation && { reviewedSources: true }),
            },
          },
          components: [
            {
              id: "root",
              component: "Column",
              children: [
                "title",
                "note",
                "threshold",
                ...(validation ? ["reviewedSources"] : []),
                "send",
                "dialog",
              ],
            },
            {
              id: "title",
              component: "Text",
              text: { "@path": "/data/title" },
            },
            {
              id: "note",
              component: "TextField",
              label: "Review note",
              value: { "@path": "/draft/note" },
              ...(validation && { "@checks": [noteCheck] }),
            },
            {
              id: "threshold",
              component: "Slider",
              label: "Review confidence threshold",
              min: 0,
              max: 1,
              value: { "@path": "/draft/threshold" },
              ...(validation && { "@checks": [thresholdCheck] }),
            },
            ...(validation
              ? [
                  {
                    id: "reviewedSources",
                    component: "CheckBox",
                    label: "I checked the source documents",
                    value: { "@path": "/draft/reviewedSources" },
                    "@checks": [sourceCheck],
                  },
                ]
              : []),
            {
              id: "send",
              component: "Button",
              child: "caption",
              ...(validation && {
                "@checks": [noteCheck, thresholdCheck, sourceCheck],
              }),
              action: {
                event: {
                  name: "followup",
                  context: {
                    message: "Review this",
                    payload: { note: { "@path": "/draft/note" } },
                  },
                },
              },
            },
            { id: "caption", component: "Text", text: "Send review" },
            {
              id: "dialog",
              component: "Dialog",
              label: "Open captured dialog",
              child: "portalNote",
            },
            {
              id: "portalNote",
              component: "TextField",
              label: "Portal note",
              value: { "@path": "/draft/portal" },
              ...(validation && {
                variant: "longText",
                "@checks": [
                  {
                    condition: {
                      "@call": "length",
                      args: { value: { "@path": "/draft/portal" }, min: 6 },
                    },
                    message:
                      "Enter at least six characters about the source review.",
                  },
                ],
              }),
            },
          ],
        },
      },
    ],
  };
}

export function dataReviewRequest() {
  return {
    title: "Monthly changes",
    operations: [],
    messages: [
      {
        version: A2UI_VERSION,
        createSurface: {
          surfaceId: "monthly-changes",
          catalogId: CATALOG_ID,
          sendDataModel: false,
          dataModel: {
            data: {
              months: [
                { month: "2026-01", change: "6731" },
                { month: "2026-02", change: "-4970" },
              ],
              excerpt: "January: 6,731 more records.",
            },
            draft: { threshold: 12500 },
          },
          components: [
            {
              id: "root",
              component: "Column",
              children: ["table", "chart", "source", "parameter", "submit"],
            },
            {
              id: "table",
              component: "DataTable",
              label: "Changes by month",
              columns: [
                { field: "month", label: "Month", kind: "rowHeader" },
                {
                  field: "change",
                  label: "Change (records)",
                  kind: "quantity",
                },
              ],
              rows: { "@path": "/data/months" },
            },
            {
              id: "chart",
              component: "BarChart",
              label: "Monthly change (records)",
              categoryField: "month",
              valueField: "change",
              rows: { "@path": "/data/months" },
            },
            {
              id: "source",
              component: "Evidence",
              title: "January activity log",
              location: "Revision 1 · page 2 · line 4",
              excerpt: { "@path": "/data/excerpt" },
            },
            {
              id: "parameter",
              component: "Slider",
              label: "Alert threshold (records)",
              min: 0,
              max: 20000,
              steps: 20000,
              value: { "@path": "/draft/threshold" },
            },
            {
              id: "submit",
              component: "Button",
              child: "caption",
              action: {
                event: {
                  name: "followup",
                  context: {
                    message: "Review this threshold",
                    payload: {
                      threshold: { "@path": "/draft/threshold" },
                    },
                  },
                },
              },
            },
            { id: "caption", component: "Text", text: "Review threshold" },
          ],
        },
      },
    ],
  };
}

export function sourceReviewRequest() {
  const rows = { "@path": "/data/sources" };
  return {
    title: "Source comparison",
    operations: [],
    messages: [
      {
        version: A2UI_VERSION,
        createSurface: {
          surfaceId: "source-comparison",
          catalogId: CATALOG_ID,
          sendDataModel: false,
          dataModel: {
            data: {
              sources: [
                {
                  label: "Report A",
                  state: "current",
                  evidence: { excerpt: "420.00", revision: 1, page: 2 },
                  measurement: { value: "420.00" },
                },
                {
                  label: "Report B",
                  state: "recheck",
                  evidence: { excerpt: "310.00", revision: 1, page: 1 },
                  measurement: { value: "" },
                },
                {
                  label:
                    "Monthly measurements from the northern observation network · 北部观测网络月度测量汇总",
                  state: "current",
                  evidence: {
                    excerpt: "9007199254740993.00",
                    revision: 2,
                    page: 4,
                  },
                  measurement: { value: "9007199254740993.00" },
                },
              ],
            },
          },
          components: [
            {
              id: "root",
              component: "Column",
              children: ["table", "chart"],
            },
            {
              id: "table",
              component: "DataTable",
              label: "Reported measurements",
              columns: [
                { field: "label", label: "Source", kind: "rowHeader" },
                { field: "state", label: "Source state" },
                {
                  field: "measurement/value",
                  label: "Distance (m)",
                  kind: "quantity",
                },
                { field: "evidence/excerpt", label: "Source text" },
                { field: "evidence/revision", label: "Revision" },
                { field: "evidence/page", label: "Page" },
              ],
              rows,
            },
            {
              id: "chart",
              component: "BarChart",
              label: "Measured distance (m)",
              categoryField: "label",
              valueField: "measurement/value",
              rows,
            },
          ],
        },
      },
    ],
  };
}
