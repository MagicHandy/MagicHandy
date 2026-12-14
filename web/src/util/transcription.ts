import { api } from "../api/client";
import { t } from "../i18n";
import { readVoice, waitForVoice } from "./voice-read";

// One recording, one upload. Retry only the idempotent status read. Keep
// the request ID local so an earlier session cannot cancel a newer job.
export async function transcribeRecording(wav: Blob, stopSequence: number | undefined, controller: AbortController): Promise<string> {
  const { signal } = controller;
  let pendingID = "";
  let expired = false;
  const cancel = () => {
    if (!pendingID) return;
    const id = pendingID;
    pendingID = "";
    void api.voiceRequestCancel(id).catch(() => undefined);
  };
  const expire = () => {
    expired = true;
    controller.abort();
  };
  if (signal.aborted) return "";
  signal.addEventListener("abort", cancel, { once: true });
  let timer = window.setTimeout(expire, 30_000);
  let uploading = true;
  try {
    let { request } = await api.voiceTranscribe(wav, "wav", stopSequence, signal);
    uploading = false;
    window.clearTimeout(timer);
    timer = window.setTimeout(expire, 90_000);
    const id = request.id;
    for (;;) {
      if (!id || request.id !== id || request.role !== "asr" || request.type !== "transcribe") {
        throw new Error(t("The voice worker returned the wrong request."));
      }
      if (request.state !== "active" && request.state !== "queued") {
        pendingID = "";
        if (request.state === "done") return signal.aborted ? "" : request.transcript?.[0]?.text?.trim() ?? "";
        if (request.state === "canceled") return "";
        throw new Error(request.error?.message || t("Transcription failed."));
      }
      pendingID = id;
      // A server can accept the upload just as the tab abandons it.
      if (signal.aborted) return "";
      const start = performance.now();
      ({ request } = await readVoice(() => api.voiceRequest(id, signal, true), signal));
      // Older servers ignore wait=1. Avoid a tight retry loop on them.
      if ((request.state === "active" || request.state === "queued") && performance.now() - start < 150) {
        await waitForVoice(150, signal);
      }
    }
  } catch (error) {
    if (expired) throw new Error(uploading ? t("Transcription upload timed out.") : t("Transcription timed out."));
    throw error;
  } finally {
    window.clearTimeout(timer);
    signal.removeEventListener("abort", cancel);
    cancel();
  }
}
