import type { SetupAssessment } from "../api/setup-assessment-types";

export function setupRequiredBytes(
  assessment: SetupAssessment,
  localInstall: boolean,
  voice: string,
  input: boolean | string,
): number {
  const selectedVoice = assessment.voice_options?.find(option => option.module === voice)?.requirement ?? assessment.voice_output;
  const inputSelected = typeof input === "string" ? input !== "none" : input;
  const selectedInput = typeof input === "string"
    ? (assessment.asr_options?.find(option => option.model === input)?.requirement ?? assessment.voice_input)
    : assessment.voice_input;
  return (localInstall && assessment.chat.status !== "unmet" ? assessment.chat.bytes : 0)
    + (voice !== "none" && selectedVoice.status !== "unmet" ? selectedVoice.bytes : 0)
    + (inputSelected && selectedInput.status !== "unmet" ? selectedInput.bytes : 0);
}
