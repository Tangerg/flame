import {
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type SyntheticEvent,
} from "react";
import { isImeKey } from "../keyboard";

function clearPartialInput(input: HTMLInputElement) {
  if (!input.validity.badInput) return false;
  // WebKit retains partial segments on a no-op clear, and WKWebView can reject NaN.
  input.valueAsNumber = 0;
  input.value = "";
  return true;
}

export function useInputValidity(
  describe: (input: HTMLInputElement) => string,
) {
  const ref = useRef<HTMLInputElement>(null);
  const [issue, setIssue] = useState<string>();
  function check(input: HTMLInputElement) {
    const message =
      input.willValidate && !input.validity.valid ? describe(input) : undefined;
    setIssue(message);
    return message === undefined;
  }
  useLayoutEffect(() => {
    if (ref.current) check(ref.current);
  });
  function discard() {
    if (ref.current) clearPartialInput(ref.current);
    setIssue(undefined);
  }
  function inspect(event: SyntheticEvent<HTMLInputElement>) {
    check(event.currentTarget);
  }
  return {
    issue,
    check,
    discard,
    input: {
      ref,
      onInput: inspect,
      onKeyUp: inspect,
      onBlur: inspect,
      onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
        if (
          event.defaultPrevented ||
          event.key !== "Escape" ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        const input = event.currentTarget;
        if (!clearPartialInput(input)) return;
        event.preventDefault();
        event.stopPropagation();
        check(input);
      },
    },
  };
}
