import { type ComponentType } from "react";
import { type CapturedSession, type SessionActionInput } from "@flame/component-sdk";
import { defineExtensionPoint } from "@/extensions/contracts";

export interface SessionActionProps {
  session: CapturedSession;
  input: SessionActionInput;
}

export interface SessionActionSpec {
  id: string;
  title: string;
  localizedTitles?: Readonly<Record<string, string>>;
  component: ComponentType<SessionActionProps>;
}

export const SESSION_ACTION = defineExtensionPoint<SessionActionSpec>({
  id: "flame.session.action",
  keying: "single",
});
