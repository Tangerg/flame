import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { createRoot, hydrateRoot } from "react-dom/client";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import { jsxDEV } from "react/jsx-dev-runtime";
import {
  defineComponent,
  isComponentDefinition,
  mutationSettlementIsUnknown,
  OperationFailure,
} from "@flame/component-sdk";
import { validateWire } from "@flame/runtime-client/validation";
import { isJSONNumber, parseJSON, stringifyJSON } from "@frame/sdk/json";

export { createPortal, createRoot, hydrateRoot, jsx, jsxDEV, jsxs, useEffect, useState };
export const sharedFragment = React.Fragment === Fragment;

export function inspect(unknown, failure, value) {
  const source = stringifyJSON({ value });
  return {
    unknown: mutationSettlementIsUnknown(unknown),
    failure: failure instanceof OperationFailure,
    validTransport: validateWire("MCPTransport", "stdio", "request").length === 0,
    refusedTransport: validateWire("MCPTransport", "unsupported", "request").length > 0,
    exact: isJSONNumber(value),
    source,
    decoded: parseJSON(source).value,
    sourceFactory: isComponentDefinition(defineComponent(() => () => null)),
  };
}
