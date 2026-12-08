interface ComposerActionLayout {
  submit: "send" | "steer" | null;
  stop: "emphasized" | "quiet" | null;
}

export function composerActionLayout({
  running,
  waiting,
  hasInput,
}: {
  running: boolean;
  waiting: boolean;
  hasInput: boolean;
}): ComposerActionLayout {
  if (waiting) return { submit: null, stop: "emphasized" };
  if (!running) return { submit: "send", stop: null };
  if (hasInput) return { submit: "steer", stop: "quiet" };
  return { submit: null, stop: "emphasized" };
}
