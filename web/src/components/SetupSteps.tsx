import { handyConnectionMethods } from "../devices/handy-methods";
import { useState } from "react";
import type {
  ASRChoice,
  ASRDevice,
  ConnectionCheckResult,
  LLMModelManagerSnapshot,
  NetworkStatus,
  PublicSettings,
  SetupJob,
  SetupStatus,
} from "../api/types";
import { formatBytes } from "../util/format";
import { DismissibleNotice } from "./DismissibleNotice";
import { SetupQwenReference, type SetupQwenReferenceProps } from "./SetupQwenReference";
import { AccessScopeChoices, configForScope, NetworkPortChecklist, type NetworkScope } from "./NetworkSetupFields";
import { NetworkSettingsPanel } from "./NetworkSettingsPanel";
import { PasswordConfirmationField } from "./PasswordConfirmationField";
import { handyModelDetail, handyModelLabel } from "./QuickSettings";
import type { RuntimeChoice } from "./SetupChatStep";
import { SetupChoice as Choice } from "./SetupChoice";
import { SetupChoiceGroup, SetupSection } from "./SetupSection";
import { SetupFailureReport } from "./SetupFailureReport";
import { LOCALE_OPTIONS, t, translateKnown, type MessageKey } from "../i18n";

// Presentational steps of the setup wizard. SetupRoute owns the state,
// ordering and backend calls; these render one step each.

export type VoiceChoice = "none" | "faster-qwen3-tts" | "chatterbox" | "external";
export type { ASRChoice, ASRDevice as ASRDeviceChoice };
export type AccessChoice = "local" | "protected";
export const HANDY_MODELS = ["handy_original", "handy_2_standard", "handy_2_pro"] as const;
export type HandyModel = (typeof HANDY_MODELS)[number];

const ASR_STEP_SUMMARIES: Partial<Record<string, MessageKey>> = {
  cohere_transcribe_2_q4: "Best accuracy for conversation. Supports all five app languages.",
  parakeet_v3_q8: "Smaller, faster model for English, Spanish, and Portuguese.",
};

export const activeSetupJob = (job?: SetupJob) => job?.status === "queued" || job?.status === "running";

export function AccessStep({
  choice,
  initialized,
  username,
  password,
  confirmation,
  locked,
  setChoice,
  setUsername,
  setPassword,
  setConfirmation,
  scope, setScope, networkRequired, networkLoaded, networkStatus, onNetworkReady, backendOnline,
}: {
  choice: AccessChoice;
  initialized: boolean;
  username: string;
  password: string;
  confirmation: string;
  locked: boolean;
  setChoice: (choice: AccessChoice) => void;
  setUsername: (value: string) => void;
  setPassword: (value: string) => void;
  setConfirmation: (value: string) => void;
  scope: NetworkScope;
  setScope: (scope: NetworkScope) => void;
  networkRequired: boolean;
  networkLoaded: boolean;
  networkStatus: NetworkStatus | null;
  onNetworkReady: (ready: boolean) => void;
  backendOnline: boolean;
}) {
  // Most installs stay on this computer, so remote setup starts folded away.
  // A saved remote configuration opens it, and it can always be set up later.
  const [remoteOpen, setRemoteOpen] = useState(false);
  const showRemote = remoteOpen || networkRequired;
  const remotePanel = scope !== "local" && <>
    {!initialized && networkStatus && <div className="form-row form-row-plain"><NetworkPortChecklist draft={configForScope(scope, networkStatus.saved ?? networkStatus.active, networkStatus)} /></div>}
    {networkRequired && !initialized && <p className="hint form-row-note">{t("Continue to create the administrator, then set up HTTPS here. Remote access stays off until the certificate is ready and you save and restart.")}</p>}
  </>;
  return <div className="setup-copy">
    <SetupSection id="setup-remote-title" title={t("Access paths")}>
      <div className="form-rows">
        <label className="toggle-line form-row"><span className="toggle"><input type="checkbox" checked={showRemote} disabled={locked || !networkLoaded} onChange={(event) => { setRemoteOpen(event.target.checked); if (!event.target.checked) setScope("local"); }} /><span className="track" aria-hidden="true" /></span><span>{t("Set up network access")}<small>{showRemote ? t("Use MagicHandy from a phone or another computer") : t("MagicHandy opens only on this computer. No ports, certificates, or sign-in are needed.")}</small></span></label>
        {!showRemote && <p className="hint form-row-note">{t("You can also set up remote access later in Settings > Access.")}</p>}
      </div>
      {showRemote && <AccessScopeChoices value={scope} disabled={locked || !networkLoaded} onChange={setScope} panel={remotePanel || undefined} />}
    </SetupSection>
    {networkRequired && initialized && <NetworkSettingsPanel key={scope} backendOnline={backendOnline && !locked} administrator initialScope={scope} onReadyChange={onNetworkReady} />}
    <SetupSection id="setup-admin-title" title={t("Administrator")}>
      {initialized ? <div className="form-rows">
        <div className="form-row"><span className="form-row-label"><strong>{t("Password protection is active.")}</strong><small>{t("Manage accounts, passwords, and your profile image from Settings > Access.")}</small></span><span className="form-row-state"><span className="status-dot" data-state="ok" aria-hidden="true" />{t("Connected")}</span></div>
      </div> : <div className="form-rows account-setup-fields">
        {scope === "local" && <label className="toggle-line form-row"><span className="toggle"><input type="checkbox" checked={choice === "protected"} disabled={locked} onChange={(event) => setChoice(event.target.checked ? "protected" : "local")} /><span className="track" aria-hidden="true" /></span><span>{t("Require an account and password")}</span></label>}
        {choice === "protected" && <>
          <label className="form-row"><span className="form-row-label"><strong>{t("Administrator username")}</strong></span><input type="text" autoComplete="username" spellCheck={false} value={username} disabled={locked} onChange={(event) => setUsername(event.target.value)} /></label>
          <div className="form-row form-row-plain"><div className="setup-fields two-columns">
            <label className="field"><span className="label">{t("Password")}</span><input type="password" autoComplete="new-password" value={password} disabled={locked} onChange={(event) => setPassword(event.target.value)} /><span className="hint">{t("At least 15 characters. A long, unique passphrase is recommended.")}</span></label>
            <PasswordConfirmationField password={password} confirmation={confirmation} disabled={locked} onChange={setConfirmation} />
          </div></div>
          <p className="hint form-row-note">{t("The password goes directly to the local account API. It is never written to installer logs, command lines, response files, or settings.")}</p>
        </>}
      </div>}
    </SetupSection>
  </div>;
}

export function WelcomeStep({ settings, patch, locked = false }: { settings: PublicSettings; patch: (patch: Partial<PublicSettings>) => void; locked?: boolean }) {
  const locale = settings.ui?.locale ?? "en";
  const chatLocale = promptLocale(settings.llm.prompt_set, locale);
  return <div className="setup-copy">
    <p>{t("Setup configures local services and optional models. Nothing downloads, builds, connects, or moves the device without a separate action.")}</p>
    <DismissibleNotice id="setup-device-safety" className="setup-notice"><strong>{t("Device safety remains active during setup.")}</strong><span>{t("Emergency Stop stays available. Connection checks never command motion.")}</span></DismissibleNotice>
    <SetupSection id="setup-language-title" title={t("Language")}><div className="form-rows">
      <label className="form-row"><span className="form-row-label"><strong>{t("App language")}</strong></span><select disabled={locked} value={locale} onChange={(event) => patch({ ui: { ...settings.ui, locale: event.target.value } })}>{LOCALE_OPTIONS.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}</select></label>
      <label className="form-row"><span className="form-row-label"><strong>{t("Chat reply language")}</strong></span><select disabled={locked} value={chatLocale} onChange={(event) => patch({ llm: { ...settings.llm, prompt_set: promptSet(event.target.value) } })}>{LOCALE_OPTIONS.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}</select></label>
    </div></SetupSection>
  </div>;
}

export function DeviceStep({ settings, handyModel, connectionKey, connectionResult, locked, setHandyModel, setConnectionKey, patchOwner, verifyCloud, addHandy }: {
  settings: PublicSettings; handyModel: HandyModel; connectionKey: string; connectionResult: ConnectionCheckResult | null; locked: boolean;
  setHandyModel: (model: HandyModel) => void; setConnectionKey: (value: string) => void; patchOwner: (owner: string) => void; verifyCloud: () => void;
  addHandy: () => void;
}) {
  const owner = settings.device.hsp_dispatch_owner;
  const keyHelp = "setup-device-key-help";
  return <div className="setup-copy">
    <SetupSection id="setup-connection-title" title={t("Device connection")}>
      <p className="hint-block">{t("Choose how The Handy connects. You can change it later on its page in Settings > Devices.")}</p>
      {settings.device.configured_devices && !settings.device.configured_devices.includes("handy") && <button type="button" className="btn btn-secondary" disabled={locked} onClick={addHandy}>{t("Add The Handy")}</button>}
      <SetupChoiceGroup labelledBy="setup-connection-title" panel={owner === "cloud_rest" ? <>
        <div className="form-row form-row-stack">
          <span className="form-row-label"><label htmlFor="setup-device-key"><strong>{t("Handy connection key")}</strong></label><small id={keyHelp}>{t("Connect your Handy in the official Handy Onboarding app; the key appears in the middle of its screen, under the picture of the device.")}</small></span>
          <div className="form-input-action">
            <input id="setup-device-key" aria-describedby={keyHelp} type="password" autoComplete="off" value={connectionKey} placeholder={settings.device.connection_key_set ? t("Saved key will be kept") : t("Enter connection key")} onChange={(event) => setConnectionKey(event.target.value)} />
            <button type="button" className="btn btn-secondary" disabled={locked || (!connectionKey.trim() && !settings.device.connection_key_set)} onClick={verifyCloud}>{t("Save and check connection")}</button>
          </div>
        </div>
        {connectionResult && <p className="form-status form-row-note" data-ok={connectionResult.ok} role="status">{connectionResult.ok ? t("Connection verified") : translateKnown(connectionResult.message || connectionResult.status)}</p>}
      </> : <p className="hint form-row-note">{t("Finish setup, then connect The Handy from the device panel in the top bar.")}</p>}>
        {handyConnectionMethods().map(method => <Choice key={method.value} selected={owner === method.value} title={method.label} detail={method.detail} onSelect={() => patchOwner(method.value)} />)}
      </SetupChoiceGroup>
    </SetupSection>
    <SetupSection id="setup-handy-model-title" title={t("Which Handy do you have?")}>
      <p className="hint-block">{t("This sets the real stroke length and speed range that every mode works within.")}</p>
      <SetupChoiceGroup label={t("Handy model")}>
        {HANDY_MODELS.map((model) => <Choice key={model} selected={handyModel === model} title={handyModelLabel(model)} detail={handyModelDetail(model)} onSelect={() => setHandyModel(model)} />)}
      </SetupChoiceGroup>
    </SetupSection>
  </div>;
}

export function VoiceStep({ setup, choice, device, autoLaunch, enableAfterInstall, parakeetSelected, asrChoice, asrDevice = "auto", locked, qwenReference, setChoice, setDevice, setAutoLaunch, setEnableAfterInstall, setParakeetSelected, setASRChoice, setASRDevice }: {
  setup: SetupStatus; choice: VoiceChoice; device: "cpu" | "cuda"; autoLaunch: boolean; enableAfterInstall: boolean; parakeetSelected: boolean;
  asrChoice?: ASRChoice; asrDevice?: ASRDevice; locked: boolean;
  setChoice: (choice: VoiceChoice) => void; setDevice: (device: "cpu" | "cuda") => void; setAutoLaunch: (enabled: boolean) => void;
  setEnableAfterInstall: (enabled: boolean) => void; setParakeetSelected: (selected: boolean) => void;
  setASRChoice?: (choice: ASRChoice) => void; setASRDevice?: (device: ASRDevice) => void;
  qwenReference?: SetupQwenReferenceProps;
}) {
  const module = setup.voice_modules.find((item) => item.id === choice);
  const asrOptions = setup.assessment?.asr_options;
  const asrCatalog = setup.asr_models;
  const hasCuratedASR = Boolean((asrOptions && asrOptions.length > 0) || (asrCatalog && asrCatalog.length > 0));
  const activeASR: ASRChoice = asrChoice ?? (parakeetSelected ? "parakeet_legacy" : "none");
  const asrSelected = activeASR !== "none";
  const selectedASROption = asrOptions?.find((item) => item.model === activeASR);
  const selectedASRCatalog = asrCatalog?.find((item) => item.id === activeASR);
  const chooseASR = (next: ASRChoice, recommendedDevice?: string) => {
    if (setASRChoice) {
      setASRChoice(next);
      return;
    }
    setParakeetSelected(next === "parakeet_legacy");
    if (setASRDevice && (recommendedDevice === "gpu" || recommendedDevice === "cpu" || recommendedDevice === "auto")) {
      setASRDevice(recommendedDevice);
    }
  };
  const canTurnOn = Boolean(module?.ready_after_install) || asrSelected || Boolean(choice === "faster-qwen3-tts" && qwenReference && !qwenReference.later && qwenReference.wav.trim() && qwenReference.transcript.trim());
  const asrChoicesList = asrOptions?.length
    ? asrOptions.map((item) => ({
      id: item.model as ASRChoice,
      name: item.name,
      summary: ASR_STEP_SUMMARIES[item.model] ? translateKnown(ASR_STEP_SUMMARIES[item.model]!) : item.summary,
      downloadSize: item.download_bytes ? formatBytes(item.download_bytes) : item.download_size,
      device: item.device,
      runnerLicense: item.license,
      modelLicense: item.model_license,
      recommended: item.model === setup.assessment?.asr_model,
      localeUnsupported: item.requirement.reason === "locale_unsupported",
      unavailable: item.requirement.status === "unmet",
      installed: item.installed,
    }))
    : (asrCatalog ?? []).map((item) => ({
      id: item.id as ASRChoice,
      name: item.name,
      summary: ASR_STEP_SUMMARIES[item.id] ? translateKnown(ASR_STEP_SUMMARIES[item.id]!) : item.summary,
      downloadSize: item.download_bytes ? formatBytes(item.download_bytes) : item.download_size,
      device: "auto",
      runnerLicense: item.runner_license,
      modelLicense: item.model_license,
      recommended: item.id === "cohere_transcribe_2_q4",
      localeUnsupported: false,
      unavailable: setup.helpers.asr === false,
      installed: false,
    }));
  const showLegacyKeepOption = hasCuratedASR && setup.parakeet.preselected;
  const asrPanel = hasCuratedASR
    ? (activeASR === "parakeet_legacy"
      ? <p className="hint form-row-note">{t("Runner license: {runner}; model license: {model}.", { runner: setup.parakeet.runner_license, model: setup.parakeet.model_license })}</p>
      : (selectedASROption || selectedASRCatalog) && <>
        {selectedASROption?.requirement.reason === "locale_unsupported" && (
          <div className="form-row form-row-stack">
            <p className="hint form-row-note">{t("Parakeet v3 supports European languages only. Switch to Cohere Transcribe 2.0 for Japanese or Chinese.")}</p>
            <button type="button" className="btn btn-secondary" disabled={locked} onClick={() => chooseASR("cohere_transcribe_2_q4", asrOptions?.find((item) => item.model === "cohere_transcribe_2_q4")?.device)}>{t("Use Cohere Transcribe 2.0")}</button>
          </div>
        )}
        {setASRDevice && <label className="form-row"><span className="form-row-label"><strong>{t("Speech recognition device")}</strong></span><select value={asrDevice} disabled={locked} onChange={(event) => setASRDevice(event.target.value as ASRDevice)}>
          <option value="auto">{t("Auto (GPU when available)")}</option>
          <option value="gpu">{t("GPU (Vulkan)")}</option>
          <option value="cpu">{t("CPU (keeps GPU VRAM free)")}</option>
        </select></label>}
        <p className="hint form-row-note">{t("Runner license: {runner}; model license: {model}.", {
          runner: selectedASROption?.license ?? selectedASRCatalog?.runner_license ?? "MIT",
          model: selectedASROption?.model_license ?? selectedASRCatalog?.model_license ?? "",
        })}</p>
      </>)
    : (parakeetSelected && <p className="hint form-row-note">{t("Runner license: {runner}; model license: {model}.", { runner: setup.parakeet.runner_license, model: setup.parakeet.model_license })}</p>);
  return <div className="setup-copy">
    <p>{t("Voice is optional. Modules that need no reference voice can turn on as soon as they finish installing.")}</p>
    <SetupSection id="setup-speech-output-title" title={t("Speech output")}>
      <SetupChoiceGroup labelledBy="setup-speech-output-title" panel={module && <>
        <p className="setup-selection-state form-row-note">{t("Selected for installation on the next step.")}</p>
        {module.supported_devices.length > 1 && <label className="form-row"><span className="form-row-label"><strong>{t("Speech output device")}</strong></span><select value={device} disabled={locked} onChange={(event) => setDevice(event.target.value as typeof device)}>{module.supported_devices.map((value) => <option key={value} value={value}>{value.toUpperCase()}</option>)}</select></label>}
        <label className="toggle-line form-row"><span className="toggle"><input type="checkbox" checked={autoLaunch} disabled={locked} onChange={(event) => setAutoLaunch(event.target.checked)} /><span className="track" aria-hidden="true" /></span><span>{t("Launch the local voice server with MagicHandy")}<small>{module.disk_estimate}</small></span></label>
        {choice === "faster-qwen3-tts" && qwenReference ? <div className="form-row form-row-plain"><SetupQwenReference {...qwenReference} /></div> : !module.ready_after_install && <p className="hint form-row-note">{t("This voice needs a reference WAV and its exact transcript before it can speak. Add them in Settings > Voice, then press Start.")}</p>}
        <p className="hint form-row-note">{t("Code license: {code}. Model license: {model}.", { code: module.license, model: module.model_license })}</p>
      </>}>
        <Choice selected={choice === "none"} title={t("No speech output")} detail={t("Use text chat only. This uses no model storage or VRAM.")} disabled={locked} onSelect={() => setChoice("none")} />
        {setup.voice_modules.map((item) => <Choice key={item.id} selected={choice === item.id} title={item.name} detail={`${translateKnown(item.summary)} ${translateKnown(item.reference_requirement)}`} badge={item.ready_after_install ? t("Ready after install") : item.recommended_for_nvidia ? t("Recommended for NVIDIA") : undefined} disabled={locked || (item.id === "faster-qwen3-tts" && !setup.hardware.nvidia)} onSelect={() => setChoice(item.id as VoiceChoice)} />)}
        <Choice selected={choice === "external"} title={t("Existing compatible voice server")} detail={t("Configure its URL, model, and optional key later in Settings > Voice.")} disabled={locked} onSelect={() => setChoice("external")} />
      </SetupChoiceGroup>
    </SetupSection>
    <SetupSection id="setup-speech-input-title" title={t("Speech input")}>
      <SetupChoiceGroup labelledBy="setup-speech-input-title" panel={asrPanel}>
        <Choice selected={!asrSelected} title={t("No speech input")} detail={t("Keep microphone transcription off. It can be added later in Voice settings.")} disabled={locked} onSelect={() => chooseASR("none")} />
        {hasCuratedASR && asrChoicesList.map((item) => (
          <Choice
            key={item.id}
            selected={activeASR === item.id}
            title={item.name}
            detail={item.installed ? `${item.summary} ${t("Already installed.")}` : `${item.summary} ${t("Download: {size}.", { size: item.downloadSize })}`}
            badge={item.recommended ? t("Recommended") : item.localeUnsupported ? t("European languages only") : undefined}
            disabled={locked || item.unavailable}
            onSelect={() => chooseASR(item.id, item.device)}
          />
        ))}
        {showLegacyKeepOption && (
          <Choice
            selected={activeASR === "parakeet_legacy"}
            title={t("Parakeet (legacy)")}
            detail={t("Already installed. Keep your current speech recognizer.")}
            disabled={locked}
            onSelect={() => chooseASR("parakeet_legacy")}
          />
        )}
        {!hasCuratedASR && (
          <Choice selected={parakeetSelected} title={setup.parakeet.name} detail={`${setup.parakeet.summary} ${t("Download: {size}.", { size: setup.parakeet.download_size })}`} disabled={locked} onSelect={() => chooseASR("parakeet_legacy")} />
        )}
      </SetupChoiceGroup>
    </SetupSection>
    {canTurnOn && <SetupSection id="setup-voice-title" title={t("Voice")}><div className="form-rows">
      <label className="toggle-line form-row"><span className="toggle"><input type="checkbox" checked={enableAfterInstall} disabled={locked} onChange={(event) => setEnableAfterInstall(event.target.checked)} /><span className="track" aria-hidden="true" /></span><span>{t("Turn voice on when installation finishes")}<small>{t("Spoken replies and the microphone start working without a trip to Settings.")}</small></span></label>
    </div></SetupSection>}
  </div>;
}

export function asrChoiceLabel(choice: ASRChoice | undefined, parakeetSelected: boolean, installed = false): string {
  const effective = choice ?? (parakeetSelected ? "parakeet_legacy" : "none");
  if (effective === "cohere_transcribe_2_q4") return installed ? t("Cohere Transcribe 2.0 installed") : t("Cohere Transcribe 2.0");
  if (effective === "parakeet_v3_q8") return installed ? t("Parakeet v3 installed") : t("Parakeet v3");
  if (effective === "parakeet_legacy") return installed ? t("Parakeet installed") : t("Parakeet");
  return t("Not selected");
}

function finishASRSummary(settings: PublicSettings, asrChoice: ASRChoice | undefined, parakeetSelected: boolean, job?: SetupJob): string {
  const completedStep = job?.steps?.find((step) => (step.id === "speech_asr" || step.id === "parakeet") && step.status === "complete");
  if (completedStep?.id === "speech_asr") {
    return asrChoiceLabel((completedStep.model as ASRChoice) ?? asrChoice, true, true);
  }
  if (completedStep?.id === "parakeet") {
    return t("Parakeet installed");
  }
  if (settings.voice?.asr_provider === "speech_local" && settings.voice.asr_local_model) {
    return asrChoiceLabel(settings.voice.asr_local_model as ASRChoice, true, true);
  }
  if (settings.voice?.asr_provider === "parakeet_managed") {
    return t("Parakeet installed");
  }
  return asrChoiceLabel(asrChoice, parakeetSelected, Boolean(job?.status === "complete"));
}

export function InstallStep({ job, submitted, runtimeChoice, voiceChoice, parakeetSelected, asrChoice, cancel, retry }: {
  job?: SetupJob; submitted: boolean; runtimeChoice: RuntimeChoice; voiceChoice: VoiceChoice; parakeetSelected: boolean; asrChoice?: ASRChoice;
  cancel: () => void; retry: () => void;
}) {
  if (!submitted) return <div className="setup-copy"><p>{t("Preparing the installation plan...")}</p></div>;
  if (!job) return <div className="setup-copy">
    <p>{t("No selected component needs installation. Existing services and skipped features were left unchanged.")}</p>
    <SetupSection id="setup-install-summary-title" title={t("Your setup")}><dl className="setup-summary-rows">
      <div><dt>{t("Model runtime")}</dt><dd>{translateKnown(runtimeChoice)}</dd></div>
      <div><dt>{t("Speech output")}</dt><dd>{translateKnown(voiceChoice)}</dd></div>
      <div><dt>{t("Speech input")}</dt><dd>{asrChoiceLabel(asrChoice, parakeetSelected, false)}</dd></div>
    </dl></SetupSection>
  </div>;
  return <div className="setup-copy">
    <p>{t("MagicHandy is installing and verifying the selected local components. You can leave this page open; the backend owns the queue.")}</p>
    <SetupSection id="setup-install-progress-title" title={t("Installation progress")}>
      <SetupJobPanel job={job} cancel={cancel} />
      {(job.status === "failed" || job.status === "cancelled") && <button type="button" className="btn btn-primary" onClick={retry}>{t("Retry installation")}</button>}
    </SetupSection>
  </div>;
}

export function FinishStep({ setup, settings, models, runtimeChoice, modelPending, voiceChoice, parakeetSelected, asrChoice, installJob, requiresSignIn }: {
  setup: SetupStatus; settings: PublicSettings; models: LLMModelManagerSnapshot | null;
  runtimeChoice: RuntimeChoice; modelPending: boolean; voiceChoice: VoiceChoice; parakeetSelected: boolean; asrChoice?: ASRChoice; installJob?: SetupJob; requiresSignIn: boolean;
}) {
  const selectedModel = models?.models.find((model) => model.id === settings.llm.model);
  const runtimeSummary = runtimeChoice === "skip"
    ? t("Skipped; chat and Autopilot remain unavailable")
    : runtimeChoice === "managed"
      ? modelPending
        ? t("Managed llama.cpp is installed. Add a model in Settings > Chat > Model to start chatting.")
        : t("Managed llama.cpp, verified with {model}", { model: selectedModel?.display_name || settings.llm.model })
      : runtimeChoice === "hosted"
        ? `${settings.llm.connections?.find(connection => connection.id === settings.llm.conversation_connection_id)?.name ?? t("Hosted model")} | ${settings.llm.connections?.find(connection => connection.id === settings.llm.conversation_connection_id)?.model ?? ""}`
        : `${runtimeChoice === "ollama" ? "Ollama" : "External llama.cpp"} | ${settings.llm.model}`;
  return <div className="setup-copy">
    <p>{t("Your choices are saved. Skipped features remain available from Settings without rerunning the Windows installer.")}</p>
    <SetupSection id="setup-finish-summary-title" title={t("Your setup")}><dl className="setup-summary-rows">
      <div><dt>{t("Data folder")}</dt><dd>{setup.data_dir}</dd></div>
      <div><dt>{t("Model runtime")}</dt><dd>{runtimeSummary}</dd></div>
      <div><dt>{t("Speech output")}</dt><dd>{translateKnown(voiceChoice)}</dd></div>
      <div><dt>{t("Speech input")}</dt><dd>{finishASRSummary(settings, asrChoice, parakeetSelected, installJob)}</dd></div>
      {settings.voice?.enabled && <div><dt>{t("Voice")}</dt><dd>{settings.voice.speak_replies ? t("On, speaking chat replies") : t("On")}</dd></div>}
      <div><dt>{t("Local address")}</dt><dd>{window.location.origin}</dd></div>
    </dl></SetupSection>
    {voiceChoice === "faster-qwen3-tts" && <p className="setup-notice">{settings.voice?.tts_reference_wav && settings.voice?.tts_reference_text
      ? t("Your Qwen voice sample and transcript are saved. You can test or change the voice in Settings > Voice.")
      : t("Qwen3-TTS is installed. Spoken replies are off until you add an audio sample and its exact transcript in Settings > Voice.")}</p>}
    {requiresSignIn && <div className="setup-notice"><strong>{t("Sign-in required after setup")}</strong><span>{t("Finishing setup ends the temporary setup session. Sign in with the administrator password you just created.")}</span></div>}
    <DismissibleNotice id="setup-before-motion" className="setup-notice"><strong>{t("Before commanding motion")}</strong><span>{t("Connect The Handy, confirm the active transport, and review speed and stroke limits in the top-bar connection manager.")}</span></DismissibleNotice>
  </div>;
}

function SetupJobPanel({ job, cancel }: { job: SetupJob; cancel: () => void }) {
  const active = activeSetupJob(job);
  const completed = job.completed_steps ?? 0;
  const total = Math.max(job.total_steps ?? job.steps?.length ?? 0, 1);
  const pureGoASR = job.kind === "speech_asr" || (job.steps?.length === 1 && job.steps[0].id === "speech_asr");
  const showTerminal = Boolean(job.output) || !pureGoASR;
  return <section className="setup-job" aria-live="polite" aria-busy={active}>
    <div><span className="status-dot" data-state={job.status === "complete" ? "ok" : job.status === "failed" ? "error" : active ? "working" : "idle"} /><strong>{translateKnown(job.message)}</strong></div>
    <progress className="setup-install-progress" max={total} value={Math.min(completed, total)} aria-label={t("Installation progress")} />
    {active && Boolean(job.bytes_total) && <progress className="setup-install-progress" max={job.bytes_total} value={Math.min(job.bytes_completed ?? 0, job.bytes_total ?? 0)} aria-label={t("Download progress")} />}
    {job.steps && <ol className="setup-install-steps">{job.steps.map((item) => <li key={item.id} data-state={item.status}><span className="status-dot" data-state={item.status === "complete" ? "ok" : item.status === "failed" ? "error" : item.status === "running" ? "working" : "idle"} /><span><strong>{item.label}</strong>{item.message && <small>{translateKnown(item.message)}</small>}</span></li>)}</ol>}
    {showTerminal && <div className="setup-terminal" role="log" aria-label={t("Installation terminal output")}><pre>{job.output || t("Waiting for installer output...")}</pre></div>}
    <SetupFailureReport job={job} />
    {active && <button type="button" className="btn btn-secondary" onClick={cancel}>{t("Cancel installation")}</button>}
  </section>;
}

export function promptSet(locale: string): string {
  return ({
    en: "magichandy_motion_v1",
    es: "magichandy_motion_v1_es",
    "pt-BR": "magichandy_motion_v1_pt_br",
    "zh-Hans": "magichandy_motion_v1_zh_hans",
    ja: "magichandy_motion_v1_ja",
  } as Record<string, string>)[locale] ?? "magichandy_motion_v1";
}

export function promptLocale(value: string, fallback: string): string {
  return ({
    magichandy_motion_v1: "en",
    magichandy_motion_v1_es: "es",
    magichandy_motion_v1_pt_br: "pt-BR",
    magichandy_motion_v1_zh_hans: "zh-Hans",
    magichandy_motion_v1_ja: "ja",
  } as Record<string, string>)[value] ?? fallback;
}
