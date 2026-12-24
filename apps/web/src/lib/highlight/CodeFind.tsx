import { useSearchState, type SearchPanelRenderer, type SearchSession } from "@pierre/diffs/react";
import { FindBar } from "@flame/ui";
import { useT } from "@/lib/i18n/index";

function CodeFind({
  search,
  inputRef,
}: {
  search: SearchSession;
  inputRef: Parameters<SearchPanelRenderer>[1];
}) {
  const t = useT();
  const { text, matchCount, currentMatchIndex } = useSearchState(search);
  return (
    <FindBar
      ref={search.panelRef}
      inputRef={inputRef}
      labels={{
        find: t("find.label"),
        previous: t("find.previous"),
        next: t("find.next"),
        close: t("common.close"),
      }}
      query={text}
      onQueryChange={(next) => search.setState({ text: next })}
      current={currentMatchIndex === undefined ? 0 : currentMatchIndex + 1}
      total={matchCount}
      onMove={search.navigate}
      onClose={search.close}
    />
  );
}

export const renderCodeFind: SearchPanelRenderer = (search, inputRef) => (
  <CodeFind search={search} inputRef={inputRef} />
);
