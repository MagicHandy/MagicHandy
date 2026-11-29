import { useEffect, useState } from "react";
import { api } from "../api/client";
import type { NextEdgeNote as Note } from "../api/edge-types";
import { t, translateKnown } from "../i18n";
import { useToast } from "../state/app-state";

export function EdgeNoteView({
  note,
  clear,
  disabled,
}: {
  note: Note;
  clear: () => Promise<unknown>;
  disabled: boolean;
}) {
  const { show } = useToast();
  const [pending, setPending] = useState(false);
  async function remove() {
    setPending(true);
    try {
      await clear();
    } catch (error) {
      show(
        translateKnown(
          error instanceof Error
            ? error.message
            : "The next Edge note could not be cleared.",
        ),
        "error",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <aside className="next-edge-note" aria-label={t("Next Edge note")}>
      <span>
        <strong>{t("Next Edge only")}</strong> {note.text}
      </span>
      <button
        type="button"
        className="btn btn-quiet"
        disabled={disabled || pending}
        onClick={() => void remove()}
      >
        {t("Clear note")}
      </button>
    </aside>
  );
}

export function NextEdgeNote({
  session,
  seq,
  disabled,
  refresh,
}: {
  session: string;
  seq?: number;
  disabled: boolean;
  refresh: () => unknown;
}) {
  const [record, setRecord] = useState<{ session: string; note: Note } | null>(
    null,
  );
  useEffect(() => {
    if (!seq) return;
    const abort = new AbortController();
    api
      .nextEdgeNote(session, abort.signal)
      .then(({ note }) => {
        if (!abort.signal.aborted) setRecord(note ? { session, note } : null);
      })
      .catch(() => {
        if (!abort.signal.aborted) setRecord(null);
      });
    return () => abort.abort();
  }, [session, seq]);
  if (!seq || record?.session !== session || record.note.seq !== seq)
    return null;
  return (
    <EdgeNoteView
      note={record.note}
      disabled={disabled}
      clear={async () => {
        await api.clearEdgeNote(session, seq);
        await refresh();
      }}
    />
  );
}
