import { immediateChatControl } from "./chat-control";

export interface VoiceSegment {
  wav: Blob;
  sequence?: number;
  manual?: boolean;
  brief?: boolean;
  controlOnly?: boolean;
  review?: boolean;
}

type Waiting = VoiceSegment & { text?: string };
const maxPending = 3;

// No partial decoding or parallel ASR requests. Give a completed short
// utterance one turn ahead of a backlog. A non-control result must wait
// for its original place. A confirmed control supersedes older requests.
export class VoiceSegmentQueue {
  private readonly pending: Waiting[] = [];
  private preferBrief = true;

  get length() { return this.pending.length; }

  add(segment: VoiceSegment) {
    const reserve = segment.brief && !segment.review && this.length === maxPending;
    if (this.length >= maxPending && !reserve) return false;
    this.pending.push(segment);
    return true;
  }

  async next(recognize: (segment: VoiceSegment) => Promise<string | undefined>) {
    const priority = this.preferBrief
      ? this.pending.findIndex(item => item.brief && !item.review && item.text === undefined)
      : -1;
    const index = Math.max(0, priority);
    const item = this.pending[index];
    this.preferBrief = index === 0;
    // Keep out-of-order work in its slot (including during the await).
    if (!index) this.pending.shift();
    const text = item.text ?? await recognize(item);
    const control = text && immediateChatControl(text);
    if (index) {
      if (text && !control && !item.controlOnly) {
        item.text = text;
        return;
      }
      this.pending.splice(index, 1);
      if (control) {
        for (let i = 0; i < index; i++) this.pending[i].review = true;
      }
    }
    if (!text || (item.controlOnly && !control)) return;
    return { text, sequence: item.sequence, review: item.review };
  }
}
