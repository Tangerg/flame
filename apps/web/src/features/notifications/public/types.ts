export type NotificationLevel = "info" | "warn" | "error";

export type OperationNotice = {
  readonly scope: AbortSignal;
  readonly pending: boolean;
  readonly detail?: string;
  readonly action?: { label: string; open(origin: HTMLElement): void };
};

export interface NotificationEntry {
  id: string;
  plugin: string;
  level: NotificationLevel;
  message: string;
  timestamp: number;
  read?: boolean;
  operation?: OperationNotice;
}
