export type EdgePreset = "numpad" | "compact";
export type EdgeAction =
  | "moving"
  | "still"
  | "gentler"
  | "faster"
  | "return"
  | "stop";
export type EdgeBindings = Record<EdgeAction, string>;
export interface EdgeKeyboardSettings {
  preset: EdgePreset;
  numpad: EdgeBindings;
  compact: EdgeBindings;
  home_row_still: boolean;
}
export interface EdgeHoldView {
  id?: string;
  active: boolean;
  phase: string;
  automatic: boolean;
  resume_at?: string;
  resume_in_seconds?: number;
  message?: string;
  holding_pace?: number;
  previous_pace?: number;
  min_pace?: number;
  max_pace?: number;
  tempo_only?: boolean;
}
export interface NextEdgeNote {
  seq: number;
  text: string;
}
