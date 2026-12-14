// Settings as a routed workspace (not an overlay). Sub-sections are real hash
// routes: #/settings/devices|media|chat|diagnostics. Routed sections share one
// Save; Devices saves each option as it changes, and prompt sets, memory and
// reset use their own immediate APIs.
import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import type { NotificationCategory, PublicSettings } from "../api/types";
import { DiagnosticsPanel } from "../components/DiagnosticsPanel";
import { EdgeKeyboardSettings } from "../components/EdgeKeyboardSettings";
import { MediaSettingsPanel } from "../components/MediaSettingsPanel";
import { VoiceSettingsPanel } from "../components/VoiceSettingsPanel";
import { rebaseSettingsDraft, settingsPatch } from "../util/settings-draft";
import { WorkspaceHead } from "../components/WorkspaceHead";
import { ThemePicker } from "../components/ThemePicker";
import { UpdateSettingsPanel } from "../components/UpdateSettingsPanel";
import { RuntimeUpdateSettings } from "../components/RuntimeUpdateSettings";
import { LOCALE_OPTIONS, normalizeLocale, t, translateKnown, type MessageKey } from "../i18n";
import { useAppState, useHashRoute, useToast } from "../state/app-state";
import type { MediaSettingsPayload } from "../api/types";
import { notificationCategories } from "../notification-preferences";
import { AccountSettingsPanel } from "../components/AccountSettingsPanel";
import { ChatSettingsPanel, resolveChatSettingsSection } from "../components/ChatSettingsPanel";
import { SettingsNavigation, SettingsNavigationLabel } from "../components/SettingsNavigation";
import { LabsSettings } from "../components/LabsSettings";
import { DevicesSettings } from "../devices/DevicesSettings";

const msg = (e: unknown) => (e instanceof Error ? translateKnown(e.message) : t("Request failed"));
const SETTING_OPTION_LABELS: Partial<Record<string, MessageKey>> = {
  normal: "Normal",
  debug: "Debug",
  trace: "Trace",
};

const optionLabel = (labels: Partial<Record<string, MessageKey>>, value: string) => {
  const label = labels[value];
  return label ? translateKnown(label) : value;
};
function notificationPreferenceOptions(): Array<{ category: NotificationCategory; label: string; detail: string }> {
  return [
    { category: "app", label: t("Routine app feedback"), detail: t("Save confirmations and other short-lived command results.") },
    { category: "system", label: t("Core and device status"), detail: t("Connection loss, recovery, and other operational state changes.") },
    { category: "library", label: t("Library and media tasks"), detail: t("Completed scans, thumbnail jobs, and media conversions.") },
    { category: "voice", label: t("Voice worker alerts"), detail: t("Speech input and output failures that need attention.") },
    { category: "updates", label: t("Software updates"), detail: t("A new stable MagicHandy release is available.") },
  ];
}
const SECTIONS = [
  { id: "general", label: "General" },
  { id: "access", label: "Access" },
  { id: "devices", label: "Devices" },
  { id: "media", label: "Media library", compact: "Media" },
  { id: "chat", label: "Chat" },
  { id: "voice", label: "Voice" },
  { id: "diagnostics", label: "Diagnostics" },
] as const;

function SettingsSections({ section, accessOnly = false }: { section: string; accessOnly?: boolean }) {
  return <SettingsNavigation className="settings-nav" label={t("Settings sections")} current={section}>
    {(accessOnly ? SECTIONS.filter(item => item.id === "access") : SECTIONS).map(item =>
      <a key={item.id} href={`#/settings/${item.id}`} aria-label={translateKnown(item.label)} title={translateKnown(item.label)} aria-current={section === item.id ? "page" : undefined}><SettingsNavigationLabel label={item.label} compact={"compact" in item ? item.compact : undefined} /></a>)}
  </SettingsNavigation>;
}

export function SettingsRoute() {
  const { backendOnline, readOnly, refresh, state } = useAppState();
  const { show } = useToast();
  const hash = useHashRoute();
  const requestedSection = hash.split("/")[2] || "general";
  // Existing model/prompt bookmarks retain their destination within Chat,
  // and the former Device section opens Devices.
  const legacyChatSection = requestedSection === "model" || requestedSection === "prompts";
  const requestedRoot = legacyChatSection ? "chat" : requestedSection === "device" ? "devices" : requestedSection;
  const section = SECTIONS.some((item) => item.id === requestedRoot) ? requestedRoot : "general";
  const chatSection = resolveChatSettingsSection(legacyChatSection ? requestedSection : hash.split("/")[3] || "conversation");
  const restricted = state?.capabilities?.configure_host === false;
  const onlyAccess = restricted || section === "access";
  // Devices reads the live snapshot and saves as it goes: no host draft.
  const ownDraft = !onlyAccess && section !== "devices";
  const [s, setS] = useState<PublicSettings | null>(null);
  // The last-saved snapshot, kept to detect unsaved voice edits: worker
  // controls act on the saved config and lock while the form is dirty.
  const [saved, setSaved] = useState<PublicSettings | null>(null);
  const [newElevenLabsKey, setNewElevenLabsKey] = useState("");
  const [clearElevenLabsKey, setClearElevenLabsKey] = useState(false);
  const [newOpenAITTSKey, setNewOpenAITTSKey] = useState("");
  const [clearOpenAITTSKey, setClearOpenAITTSKey] = useState(false);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [saving, setSaving] = useState(false);
  const mounted = useRef(true);
  const loadGeneration = useRef(0);
  const inFlightLoad = useRef(false);
  const reloadNeeded = useRef(false);
  const credentialRevision = useRef("");
  const savingRef = useRef(false);
  const hasCredentialEdit = useRef(false);
  hasCredentialEdit.current = Boolean(newElevenLabsKey.trim() || clearElevenLabsKey || newOpenAITTSKey.trim() || clearOpenAITTSKey);
  const savedRef = useRef(saved);
  savedRef.current = saved;
  const draftRef = useRef(s);
  draftRef.current = s;
  const locked = !backendOnline || readOnly || loading || state?.capabilities?.configure_host === false;
  // These sections save immediately elsewhere (the device panel, Settings >
  // Devices, Access). Follow their confirmed values so Save never sends a
  // stale copy back, while unrelated edits in the draft stay.
  const live = state?.settings;
  const liveSections = live && { device: live.device, motion: live.motion, server: live.server, estim: live.estim, vibration: live.vibration };
  const liveKey = JSON.stringify(liveSections);
  const previousLiveKey = useRef(liveKey);
  const liveVoiceASR = live?.voice && {
    enabled: live.voice.enabled,
    asr_provider: live.voice.asr_provider,
    parakeet_source: live.voice.parakeet_source,
    asr_local_model: live.voice.asr_local_model,
    asr_device: live.voice.asr_device,
    asr_worker_path: live.voice.asr_worker_path,
    asr_worker_args: live.voice.asr_worker_args,
  };
  const liveVoiceASRKey = JSON.stringify(liveVoiceASR);
  const previousLiveVoiceASRKey = useRef(liveVoiceASRKey);

  useEffect(() => {
    if (previousLiveKey.current === liveKey) return;
    previousLiveKey.current = liveKey;
    const baseline = savedRef.current;
    if (!liveSections || !baseline) return;
    const next: PublicSettings = { ...baseline, ...liveSections, server: liveSections.server ?? baseline.server };
    setS((draft) => draft ? rebaseSettingsDraft(baseline, draft, next) : draft);
    setSaved(draftRef.current ? rebaseSettingsDraft(draftRef.current, baseline, next) : next);
  }, [liveKey]);

  // Keep persisted ASR activations (for example a speech model upgrade that
  // completes while the user is on another Settings section or tab) reconciled
  // into the Settings draft while preserving unrelated unsaved edits.
  useEffect(() => {
    if (previousLiveVoiceASRKey.current === liveVoiceASRKey) return;
    previousLiveVoiceASRKey.current = liveVoiceASRKey;
    const baseline = savedRef.current;
    if (!liveVoiceASR || !baseline) return;
    const baselineKey = JSON.stringify({
      enabled: baseline.voice.enabled,
      asr_provider: baseline.voice.asr_provider,
      parakeet_source: baseline.voice.parakeet_source,
      asr_local_model: baseline.voice.asr_local_model,
      asr_device: baseline.voice.asr_device,
      asr_worker_path: baseline.voice.asr_worker_path,
      asr_worker_args: baseline.voice.asr_worker_args,
    });
    if (baselineKey === liveVoiceASRKey) return;
    if (!ownDraft) {
      reloadNeeded.current = true;
      return;
    }
    void load(true);
  }, [liveVoiceASRKey, ownDraft]);

  async function load(preserveDraft = false) {
    if (!mounted.current) return;
    const generation = ++loadGeneration.current;
    inFlightLoad.current = true;
    reloadNeeded.current = false;
    setLoading(true);
    setLoadError("");
    try {
      const res = await api.getSettings();
      if (!mounted.current || generation !== loadGeneration.current) return;
      // The credential revision changes only when a key changes, so unrelated
      // saves elsewhere (a motion slider, Speak replies) cannot block a key save.
      if (!preserveDraft || !hasCredentialEdit.current) credentialRevision.current = res.credential_revision ?? res.status?.loaded_at ?? "";
      const baseline = savedRef.current;
      setS((draft) => preserveDraft && baseline && draft
        ? rebaseSettingsDraft(baseline, draft, res.settings)
        : res.settings);
      setSaved(preserveDraft && baseline && draftRef.current
        ? rebaseSettingsDraft(draftRef.current, baseline, res.settings)
        : res.settings);
    } catch (e) {
      if (mounted.current && generation === loadGeneration.current) setLoadError(msg(e));
    } finally {
      if (mounted.current && generation === loadGeneration.current) {
        inFlightLoad.current = false;
        setLoading(false);
      }
    }
  }
  useEffect(() => {
    mounted.current = true;
    // Account/security pages use their own bounded endpoints. They should not
    // wait for host settings, and visiting them must preserve an existing draft.
    // Restart a load if none has settled yet, if an in-flight load was
    // invalidated by leaving a draft section, or if a voice activation landed
    // while away.
    if (ownDraft) {
      if (!savedRef.current || reloadNeeded.current) {
        void load(Boolean(savedRef.current));
      }
    } else {
      setLoading(false);
    }
    return () => {
      if (inFlightLoad.current) {
        inFlightLoad.current = false;
        reloadNeeded.current = true;
      }
      mounted.current = false;
      loadGeneration.current += 1;
    };
  }, [ownDraft]);

  function patchUI(p: Partial<NonNullable<PublicSettings["ui"]>>) {
    setS((cur) => (cur ? {
      ...cur,
      ui: {
        ...cur.ui,
        locale: cur.ui?.locale ?? "en",
        ...p,
      },
    } : cur));
  }
  function patchNotificationCategory(category: NotificationCategory, enabled: boolean) {
    const current = notificationCategories(s?.ui?.notification_categories);
    patchUI({
      notification_categories: enabled
        ? Array.from(new Set([...current, category]))
        : current.filter((item) => item !== category),
    });
  }
  function patchLLM(p: Partial<PublicSettings["llm"]>) {
    setS((cur) => (cur ? { ...cur, llm: { ...cur.llm, ...p } } : cur));
  }
  // Spread rather than rebuilding the object field by field: this section owns
  // a dozen settings now, and an enumerated rebuild silently drops whichever
  // one a later change forgets to list.
  function patchMedia(p: Partial<MediaSettingsPayload>) {
    setS((cur) => (cur
      ? { ...cur, media: { ...cur.media, library_paths: cur.media?.library_paths ?? [], ...p } }
      : cur));
  }
  function patchMotion(p: Partial<PublicSettings["motion"]>) {
    setS((cur) => (cur ? { ...cur, motion: { ...cur.motion, ...p } } : cur));
  }
  function patchVoice(p: Partial<PublicSettings["voice"]>) {
    setS((cur) => (cur ? { ...cur, voice: { ...cur.voice, ...p } } : cur));
  }
  function patchChat(p: Partial<NonNullable<PublicSettings["chat"]>>) {
    setS((cur) => (cur ? {
      ...cur,
      chat: {
        startup_behavior: cur.chat?.startup_behavior ?? "previous",
        keep_unsaved_on_exit: cur.chat?.keep_unsaved_on_exit ?? false,
        ...p,
      },
    } : cur));
  }

  async function save() {
    if (!s || !saved || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    const elevenLabsKey = newElevenLabsKey.trim();
    const openAITTSKey = newOpenAITTSKey.trim();
    const update = settingsPatch(saved, s, {
      elevenlabs: elevenLabsKey || (clearElevenLabsKey ? "" : undefined),
      openai_tts: openAITTSKey || (clearOpenAITTSKey ? "" : undefined),
    });
    try {
      if (hasCredentialEdit.current) update.credential_revision = credentialRevision.current;
      await api.saveSettings(update);
      show(t("Settings saved."));
      refresh();
      if (mounted.current) {
        setNewElevenLabsKey("");
        setClearElevenLabsKey(false);
        setNewOpenAITTSKey("");
        setClearOpenAITTSKey(false);
        await load();
      }
    } catch (e) {
      show(msg(e), "error");
    } finally {
      savingRef.current = false;
      if (mounted.current) setSaving(false);
    }
  }

  function applyReset(settings: PublicSettings) {
    loadGeneration.current += 1;
    setS(settings);
    setSaved(settings);
    setNewElevenLabsKey("");
    setClearElevenLabsKey(false);
    setNewOpenAITTSKey("");
    setClearOpenAITTSKey(false);
  }

  if (onlyAccess) return <>
    <WorkspaceHead title={t("Settings")} />
    <div className="settings-layout">
      <SettingsSections section="access" accessOnly={restricted} />
      <div className="settings-main">
        {restricted && <p className="hint-block">{t("Host settings and diagnostics are managed by an administrator.")}</p>}
        <section className="panel settings-panel access-panel"><AccountSettingsPanel backendOnline={backendOnline} /></section>
      </div>
    </div>
  </>;

  if (section === "devices") return <>
    <WorkspaceHead title={t("Settings")} />
    <div className="settings-layout">
      <SettingsSections section="devices" />
      <div className="settings-main">
        <section className="panel settings-panel devices-settings">
          <DevicesSettings page={hash.split("/")[3] ?? ""} />
        </section>
      </div>
    </div>
  </>;

  if (!s || !state) return (
    <>
      <WorkspaceHead title={t("Settings")} />
      {loadError ? (
        <div className="empty-state compact-empty" role="alert">
          <h2>{t("Settings unavailable")}</h2>
          <p>{loadError}</p>
          <button type="button" className="btn btn-secondary" onClick={() => void load()}>{t("Retry")}</button>
        </div>
      ) : (
        <p className="form-status" role="status">{loading || !state ? t("Loading settings…") : t("Settings unavailable.")}</p>
      )}
    </>
  );

  const opt = s.options ?? {
    hsp_dispatch_owners: [],
    api_application_id_sources: [],
    diagnostics_verbosities: [],
    motion_styles: [],
    llm_providers: [],
    llama_cpp_modes: [],
    llm_managed_load_policies: [],
    llama_cpp_context_sizes: [],
    llm_reasoning_modes: [],
    llm_max_output_tokens: [],
    llm_chat_voices: [],
    llm_user_anatomies: [],
    prompt_sets: [],
    tts_providers: [],
    asr_providers: [],
    parakeet_sources: [],
    tts_devices: [],
    chat_startup_behaviors: [],
    locales: [],
    themes: [],
  };
  const sel = (value: string, onChange: (v: string) => void, options: string[] = []) => (
    <select value={value} disabled={locked} onChange={(e) => onChange(e.target.value)}>
      {(options.length ? options : [value]).map((o) => (
        <option key={o} value={o}>{optionLabel(SETTING_OPTION_LABELS, o)}</option>
      ))}
    </select>
  );
  const incompleteModel = s?.llm.connections?.some(connection => !connection.model.trim() && (connection.id === s.llm.conversation_connection_id || (s.llm.motion_planner?.provider === "connection" && connection.id === s.llm.motion_planner.connection_id))) ?? false;
  const saveActions = <div className="row-actions settings-actions">
    <button type="button" className="btn btn-primary" onClick={() => void save()} disabled={locked || saving || incompleteModel}>{saving ? t("Saving settings") : t("Save settings")}</button>
    {incompleteModel && <p className="hint">{t("Choose a model for each selected connection before saving settings.")}</p>}
    {locked && <span className="form-status">{loading ? t("Refreshing settings") : backendOnline ? t("Read-only client") : t("Core offline")}</span>}
  </div>;

  return (
    <>
      <WorkspaceHead title={t("Settings")} />
      <div className="settings-layout">
      <SettingsSections section={section} />
      <div className="settings-main">

      {loadError && (
        <div className="empty-state compact-empty" role="alert">
          <h2>{t("Settings refresh failed")}</h2>
          <p>{loadError}</p>
          <button type="button" className="btn btn-secondary" onClick={() => void load()}>{t("Retry")}</button>
        </div>
      )}
      {loading && <p className="form-status" role="status">{t("Refreshing settings…")}</p>}

      <section className="panel settings-panel">
        {section === "chat" && <ChatSettingsPanel section={chatSection} settings={s} saved={saved} activeLLM={state?.settings?.llm} modelRouting={state?.settings?.model_routing} options={opt} locked={locked} patchLLM={patchLLM} patchChat={patchChat} actions={saveActions} />}

        {section === "general" && (
          <>
            <h2 className="section-title">{t("General")}</h2>
            <div className="group">
              <h3 className="group-title">{t("Interface")}</h3>
              <label className="field">
                <span className="label">{t("Language")}</span>
                <select
                  aria-label={t("Language")}
                  value={normalizeLocale(s.ui?.locale)}
                  disabled={locked}
                  onChange={(event) => patchUI({ locale: event.target.value })}
                >
                  {LOCALE_OPTIONS.filter((locale) => !(opt.locales?.length) || opt.locales.includes(locale.value)).map((locale) => (
                    <option key={locale.value} value={locale.value}>{locale.label}</option>
                  ))}
                </select>
                <span className="hint-block">{t("The saved language is shared by every open tab and applies after Save settings.")}</span>
              </label>
              <ThemePicker
                collapsible
                value={s.ui?.theme}
                allowedThemes={opt.themes}
                disabled={locked}
                onChange={(theme) => patchUI({ theme })}
              />
              <label className="toggle-line">
                <span className="toggle"><input type="checkbox" checked={s.ui?.show_remote_navigation !== false} disabled={locked} onChange={event => patchUI({ show_remote_navigation: event.target.checked })} /><span className="track" aria-hidden="true" /></span>
                <span>{t("Show Remote in sidebar")}</span>
              </label>
              <p className="hint-block">{t("Hides only the shortcut. The remote remains available at its own address. Applies to every browser after Save settings.")}</p>
            <p className="hint-block"><a href="#/settings/access/profile">{t("Manage hidden informational notices")}</a></p>
            </div>
            <EdgeKeyboardSettings value={s.ui?.edge_keyboard} disabled={locked} onChange={edge_keyboard => patchUI({ edge_keyboard })} />
            <section className="group" aria-labelledby="edge-model-control">
              <h3 className="group-title" id="edge-model-control">{t("Edge controls")}</h3>
              <label className="field">
                <span className="label">{t("When the model can use Edge now or Pause")}</span>
                <select disabled={locked} value={s.autopilot?.allow_edge_controls ? "autopilot" : "message"}
                  onChange={event => {
                    const enabled = event.target.value === "autopilot";
                    setS(current => current ? { ...current, autopilot: { ...current.autopilot, allow_edge_controls: enabled } } : current);
                  }}>
                  <option value="message">{t("Only in response to a message")}</option>
                  <option value="autopilot">{t("Also during Advanced Autopilot")}</option>
                </select>
              </label>
              <p className="hint-block">{t("Typed and spoken messages use the same controls. Autopilot requires an Advanced (with reasoning) motion planner. Pause waits for you to resume.")}</p>
            </section>
            <LabsSettings/>
            <div className="group">
              <h3 className="group-title">{t("Updates")}</h3>
              <UpdateSettingsPanel
                currentVersion={state?.version}
                automatic={(s.ui?.update_check_mode ?? "automatic") !== "manual"}
                preferenceDisabled={locked}
                checkDisabled={!backendOnline || loading}
                onAutomaticChange={(automatic) => patchUI({ update_check_mode: automatic ? "automatic" : "manual" })}
              />
              <RuntimeUpdateSettings
                automatic={(s.ui?.runtime_update_mode ?? "automatic") !== "manual"}
                preferenceDisabled={locked}
                actionDisabled={locked || !backendOnline}
                onAutomaticChange={(automatic) => patchUI({ runtime_update_mode: automatic ? "automatic" : "manual" })}
              />
            </div>
            <div className="group">
              <h3 className="group-title">{t("Notification history")}</h3>
              <p className="hint-block">{t("Choose which events create bell history and unread badges. Live activity, offline state, and Emergency Stop remain visible regardless.")}</p>
              <div className="notification-preference-list">
                {notificationPreferenceOptions().map((option) => (
                  <label className="toggle-line" key={option.category}>
                    <span className="toggle"><input type="checkbox" checked={notificationCategories(s.ui?.notification_categories).includes(option.category)} disabled={locked} onChange={(event) => patchNotificationCategory(option.category, event.target.checked)} /><span className="track" aria-hidden="true" /></span>
                    <span>{option.label}<small>{option.detail}</small></span>
                  </label>
                ))}
              </div>
            </div>
            <div className="group">
              <h3 className="group-title">{t("Guided setup")}</h3>
              <p className="hint-block">{t("Review device, model, and optional voice choices in the same guided flow used after installation.")}</p>
              <a className="btn btn-secondary settings-setup-link" href="#/setup/reconfigure">{t("Run setup again")}</a>
            </div>
          </>
        )}

        {section === "media" && (
          <>
            <h2 className="section-title">{t("Media library")}</h2>
            <MediaSettingsPanel
              media={s.media ?? { library_paths: [] }}
              savedMedia={saved?.media ?? { library_paths: [] }}
              limitVideoScriptSpeed={s.motion.apply_video_speed_limit ?? false}
              onLimitVideoScriptSpeedChange={(enabled) => patchMotion({ apply_video_speed_limit: enabled })}
              locked={locked}
              onChange={patchMedia}
            />
          </>
        )}

        {section === "voice" && <VoiceSettingsPanel
          settings={s}
          savedVoiceSettings={saved?.voice}
          locked={locked}
          dirty={JSON.stringify(s.voice) !== JSON.stringify(saved?.voice) || Boolean(newElevenLabsKey.trim()) || clearElevenLabsKey || Boolean(newOpenAITTSKey.trim()) || clearOpenAITTSKey}
          upgradeDirty={
            JSON.stringify(s.voice) !== JSON.stringify(saved?.voice) ||
            Boolean(newElevenLabsKey.trim()) ||
            clearElevenLabsKey ||
            Boolean(newOpenAITTSKey.trim()) ||
            clearOpenAITTSKey ||
            JSON.stringify(s.llm) !== JSON.stringify(saved?.llm) ||
            (s.ui?.locale ?? "") !== (saved?.ui?.locale ?? "")
          }
          patch={patchVoice}
          newKey={newElevenLabsKey}
          setNewKey={(value) => { setNewElevenLabsKey(value); if (value.trim()) setClearElevenLabsKey(false); }}
          clearKey={clearElevenLabsKey}
          setClearKey={(value) => { setClearElevenLabsKey(value); if (value) setNewElevenLabsKey(""); }}
          newOpenAIKey={newOpenAITTSKey}
          setNewOpenAIKey={(value) => { setNewOpenAITTSKey(value); if (value.trim()) setClearOpenAITTSKey(false); }}
          clearOpenAIKey={clearOpenAITTSKey}
          setClearOpenAIKey={(value) => { setClearOpenAITTSKey(value); if (value) setNewOpenAITTSKey(""); }}
          onRuntimeChanged={() => {
            void refresh();
            void load(true);
          }}
        />}

        {section === "diagnostics" && (
          <>
            <h2 className="section-title">{t("Diagnostics")}</h2>
            <div className="group">
              <h3 className="group-title">{t("Logging")}</h3>
              <label className="field"><span className="label">{t("Diagnostics verbosity")}</span>{sel(s.diagnostics.verbosity, (v) => setS((cur) => (cur ? { ...cur, diagnostics: { verbosity: v } } : cur)), opt.diagnostics_verbosities)}</label>
              <p className="hint-block">{t("Higher levels record more runtime detail for the diagnostic report.")}</p>
            </div>
            <DiagnosticsPanel locked={locked} onReset={applyReset} />
          </>
        )}


        {section !== "chat" && saveActions}
      </section>
      </div>
      </div>
    </>
  );
}
