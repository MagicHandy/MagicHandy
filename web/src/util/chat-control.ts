import phrases from "../../../internal/chat/control_phrases.json";

// This only chooses composer priority. The server interprets the original
// message against the current controller, playback, and motion settings.
export function immediateChatControl(message: string): "pause" | "stop" | undefined {
  const words = message.toLowerCase().split(/[\p{White_Space}\p{P}\p{S}]+/u).filter(Boolean).join(" ")
    .replace(/ right now$/, "").replace(/ now$/, "");
  if (phrases.pause.includes(words)) return "pause";
  if (phrases.stop.includes(words)) return "stop";
}
