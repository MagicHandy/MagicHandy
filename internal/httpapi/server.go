// Package httpapi exposes the local browser UI and core HTTP API routes.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/accounts"
	"github.com/mapledaemon/MagicHandy/internal/audit"
	"github.com/mapledaemon/MagicHandy/internal/autoblow"
	"github.com/mapledaemon/MagicHandy/internal/ble"
	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/chatapp"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/estim"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/media"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/netaccess"
	"github.com/mapledaemon/MagicHandy/internal/patterns"
	"github.com/mapledaemon/MagicHandy/internal/persona"
	"github.com/mapledaemon/MagicHandy/internal/remote"
	"github.com/mapledaemon/MagicHandy/internal/transport"
	"github.com/mapledaemon/MagicHandy/internal/updatecheck"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

const serviceName = "magichandy"
const stopSequenceHeader = "X-MagicHandy-Stop-Sequence"
const maxJSONBodyBytes = 64 << 10

// VersionInfo identifies the build served by the HTTP API.
type VersionInfo struct {
	Version string
	Commit  string
}

// Runtime contains app runtime collaborators exposed through HTTP diagnostics.
type Runtime struct {
	// OpenAI endpoints are injectable only for isolated protocol tests.
	OpenAIHTTPClient   *http.Client
	OpenAIIssuer       string
	OpenAIBaseURL      string
	Traces             *diagnostics.TraceRing
	Transport          transport.DiagnosticsProvider
	MotionTransport    transport.Transport
	MotionSimulated    bool
	LLMProvider        llm.Provider
	LLMHTTPClient      *http.Client
	CloudBaseURL       string
	CloudHTTPClient    *http.Client
	IntifaceHTTPClient *http.Client
	// IntifaceSimulatorAddress replaces the saved Intiface address in
	// -simulate-motion builds, so no real device is ever reached.
	IntifaceSimulatorAddress string
	BrowserBluetoothBridge   *transport.BrowserBluetoothBridge
	// CoyoteConnector replaces the Bluetooth worker, for simulation and tests.
	CoyoteConnector          estim.Connector
	NativeBluetoothConnector ble.Connector
	// AutoblowClient points the Autoblow devices at a simulator in
	// -simulate-motion builds and tests; the zero value reaches Autoblow's
	// cloud. AutoblowSimulated names them as simulated.
	AutoblowClient    autoblow.Options
	AutoblowSimulated bool
	// ExecutablePath makes first-party worker discovery deterministic and
	// injectable in tests. Empty falls back to os.Executable.
	ExecutablePath      string
	UpdateHTTPClient    *http.Client
	UpdateReleaseAPIURL string
	// Accounts is the process account domain. Nil creates one over Store's
	// shared datastore. AuthenticationRequired protects every route except the
	// deliberately public health, login/bootstrap, and Emergency Stop edges.
	Accounts               *accounts.Store
	AuthenticationRequired bool
	SecureCookies          bool
	RemoteURL              string
	AllowedBrowserHosts    []string
	NetworkPolicy          *netaccess.Policy
	NetworkCertificates    netaccess.CertificateProvider
	NetworkAutomation      *netaccess.Automation
}

// Server owns the local HTTP routes and embedded static asset serving.
type Server struct {
	summaries           stateSummaries
	assets              compressedAssets
	static              fs.FS
	logger              *slog.Logger
	store               *config.Store
	accounts            *accounts.Store
	auditStore          *audit.Store
	accessAudit         *audit.Recorder
	auth                authenticationRuntime
	access              sessionActivityRuntime
	accessWG            sync.WaitGroup
	networkPolicy       *netaccess.Policy
	networkCertificates netaccess.CertificateProvider
	networkAutomation   *netaccess.Automation
	requestAdmission    requestAdmissionRuntime
	stopAdmission       stopAdmissionRuntime
	traces              *diagnostics.TraceRing
	traceArchive        *traceArchiveWriter
	faultArchive        *traceArchiveWriter
	planningArchive     *traceArchiveWriter
	planningSequence    atomic.Uint64
	faults              motionFaultState
	transport           transport.DiagnosticsProvider
	cloud               cloudRuntime
	bluetooth           bluetoothRuntime
	intiface            intifaceRuntime
	coyote              coyoteRuntime
	autoblow            autoblowRuntime
	nativeBluetooth     nativeBluetoothRuntime
	handys              handyConnectionsRuntime
	motion              motionRuntime
	lab                 llmLabRuntime
	// autopilotHold remembers a human's standing wish to keep continuous motion.
	autopilotHold     autopilotStandingHold
	llm               llmRuntime
	llmRequests       llmRequestCoordinator
	cloudRequests     llmRequestCoordinator
	hostedRequests    hostedRequestLanes
	cloudPlanning     cloudPlanningRuntime
	motionReview      motionReviewRuntime
	edgePaces         edgePaceCache
	llmAutoloadMu     sync.Mutex
	llmAutoloadCancel context.CancelFunc
	llmAutoloadWG     sync.WaitGroup
	llmAutoloadID     uint64
	modelCheck        modelCheckRuntimeState
	// runtimeUpdater starts a managed llama.cpp install; tests replace it so
	// nothing downloads a runtime.
	runtimeUpdater        func(backend string) (llm.ManagedLlamaRuntimeBuild, error)
	runtimeUpdateMu       sync.Mutex
	runtimeUpdateDone     chan struct{}
	models                *llm.ModelManager
	managedLLM            *llm.ManagedLlamaRuntimeManager
	setup                 *setupManager
	updates               *updatecheck.Checker
	controller            controllerRuntime
	commands              commandRuntime
	observations          observationRuntime
	personalization       personalizationRuntime
	personas              *persona.Store
	modes                 *modes.Manager
	voice                 *voice.Manager
	voiceExecutable       string
	voiceDataDir          string
	voiceModuleUpdates    voiceModuleUpdateCache
	voiceASRUpgrades      voiceASRUpgradeCache
	elevenLabs            elevenLabsRuntime
	credentialSalt        [16]byte
	credentialSaltOnce    sync.Once
	voiceAutoloadMu       sync.Mutex
	voiceAutoloadCancel   context.CancelFunc
	voiceAutoloadWG       sync.WaitGroup
	voiceAutoloadID       uint64
	stopSequence          atomic.Uint64
	positionResetSequence atomic.Uint64
	quiescing             atomic.Bool
	lifecycleCtx          context.Context
	lifecycleCancel       context.CancelFunc
	quiesceOnce           sync.Once
	closeOnce             sync.Once

	personaMutationMu  sync.Mutex
	chatWorkspace      *chatapp.Workspace
	chatRepair         chatRepairRuntime
	chatSpeechMu       chatPublicationGate
	chatSpeechRequests map[int64]string
	hostPathPicker     hostPathPicker
	chatLog            *chat.MessageLog
	patterns           *patterns.Library
	media              *media.Catalog
	mediaSync          *mediaSyncRuntime
	remoteURL          string
	remote             *remote.Hub
	started            time.Time
	version            VersionInfo
	handler            http.Handler
}

// New wires the HTTP API to the embedded static assets and structured logger.
func New(static fs.FS, logger *slog.Logger, store *config.Store, runtime Runtime, version VersionInfo) (*Server, error) {
	if static == nil {
		return nil, errors.New("static filesystem is required")
	}
	if store == nil {
		return nil, errors.New("settings store is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	runtime = normalizeRuntime(runtime)
	accountStore, authRuntime, err := newAuthenticationComponents(store, runtime)
	if err != nil {
		return nil, err
	}

	// Settings owns the one process database handle. Every sibling persistence
	// domain borrows it so pooling, writer serialization, and shutdown have one
	// lifecycle boundary.
	personalization, err := newPersonalizationRuntime(store.Datastore())
	if err != nil {
		return nil, err
	}
	if personalization.memory.Recovered() {
		logger.Warn("memory store recovered with defaults", "data_dir", store.DataDir())
	}
	if personalization.prompts.Recovered() {
		logger.Warn("prompt set store recovered with defaults", "data_dir", store.DataDir())
	}
	modelManager, err := llm.OpenModelManagerWithDatabase(store.Datastore())
	if err != nil {
		personalization.Close()
		return nil, err
	}
	managedLLM, err := llm.OpenManagedLlamaRuntimeManager(store.DataDir())
	if err != nil {
		_ = modelManager.Close()
		personalization.Close()
		return nil, err
	}

	lifecycleCtx, lifecycleCancel := context.WithCancel(context.Background())
	server := &Server{
		static:              static,
		logger:              logger,
		store:               store,
		accounts:            accountStore,
		auth:                authRuntime,
		access:              newSessionActivityRuntime(),
		networkPolicy:       runtime.NetworkPolicy,
		networkCertificates: runtime.NetworkCertificates,
		networkAutomation:   runtime.NetworkAutomation,
		traces:              runtime.Traces,
		transport:           runtime.Transport,
		cloud:               newCloudRuntime(runtime),
		bluetooth:           newBluetoothRuntime(runtime),
		intiface:            newIntifaceRuntime(runtime),
		motion:              newMotionRuntime(runtime),
		llm:                 newLLMRuntime(runtime),
		models:              modelManager,
		managedLLM:          managedLLM,
		updates:             newUpdateChecker(runtime, version),
		controller:          newControllerRuntime(),
		commands:            newCommandRuntime(),
		remote:              remote.NewHub(nil),
		remoteURL:           runtime.RemoteURL,
		hostPathPicker:      systemHostPathPicker,
		personalization:     personalization,
		lifecycleCtx:        lifecycleCtx,
		lifecycleCancel:     lifecycleCancel,
		started:             time.Now().UTC(),
		version:             version,
	}
	server.initCloudPlanning(runtime)
	if server.networkAutomation == nil {
		server.networkAutomation = netaccess.NewAutomation(store.DataDir())
	}
	server.setup = newSetupManager(
		lifecycleCtx,
		store.DataDir(),
		runtime.ExecutablePath,
		logger,
		server.applyInstalledVoiceModule,
		server.applyInstalledParakeet,
	)
	server.configureSetupManager()

	settings, _ := store.Snapshot()
	if err := server.openRuntimeDomains(runtime, settings); err != nil {
		lifecycleCancel()
		if server.cloudPlanning.auth != nil {
			server.cloudPlanning.auth.Close()
		}
		server.networkAutomation.Close()
		managedLLM.Close()
		_ = modelManager.Close()
		personalization.Close()
		return nil, err
	}

	server.configureDeviceWorkers(runtime, settings, logger)
	server.activate(runtime, settings)
	server.networkAutomation.StartRenewal()
	return server, nil
}

func (s *Server) openRuntimeDomains(runtime Runtime, settings config.Settings) error {
	manager, err := s.newModeManager()
	if err != nil {
		return err
	}
	s.modes = manager
	s.configureVoice(settings.Voice, setupLocaleFromSettings(settings), runtime.ExecutablePath, s.store.DataDir())
	if err := s.openPersistentDomains(settings.Media.LibraryPaths, settings.Chat); err != nil {
		s.modes.Shutdown()
		if s.voice != nil {
			s.voice.Shutdown()
		}
		return err
	}
	return nil
}

func (s *Server) activate(runtime Runtime, settings config.Settings) {
	s.openMotionFaults()
	s.traceArchive = newTraceArchiveWriter(s.writeLastMotionTrace)
	s.faultArchive = newTraceArchiveWriter(s.writeLastMotionFault)
	s.planningArchive = newTraceArchiveWriter(func(ctx context.Context, b []byte) { s.writeDiagnosticDocument(ctx, lastPlanningFailureKey, b) })
	s.auditStore = audit.NewStore(s.store.Datastore())
	s.accessAudit = audit.NewRecorder(s.auditStore)
	s.accessAudit.Record(audit.Event{Kind: audit.ServerStarted, Outcome: "success", Epoch: s.controller.epoch})
	mux := http.NewServeMux()
	s.routes(mux)
	delivery := s.trackCommandDelivery(mux)
	sessions := s.trackSessionActivity(delivery)
	authorized := s.authorizeRoutes(sessions)
	admitted := s.admitHTTPRequests(s.authenticateRequests(authorized))
	browser := protectBrowserRequests(runtime.AllowedBrowserHosts, admitted)
	s.handler = logRequests(s.logger, securityHeaders(runtime.SecureCookies, s.protectNetworkRequests(browser)))
	if s.runtimeUpdater == nil && s.managedLLM != nil {
		s.runtimeUpdater = s.managedLLM.StartBuild
	}
	// An automatic runtime update loads the model itself once it finishes.
	if !s.startManagedRuntimeUpdate(settings) {
		s.startLLMAutoload(settings.LLM)
	}
	s.startVoiceAutoload(settings.Voice)
	s.startMediaAutoScan(settings.Media)
	s.startAccessWatchdog()
}

func normalizeRuntime(runtime Runtime) Runtime {
	if runtime.NetworkPolicy != nil && runtime.NetworkPolicy.Config.Mode != netaccess.Local {
		runtime.AuthenticationRequired = true
		runtime.SecureCookies = true
	}
	if runtime.Traces == nil {
		runtime.Traces = diagnostics.NewTraceRing(1)
	}
	if runtime.Transport == nil {
		runtime.Transport = transport.NewSimulator()
	}
	return runtime
}

func (s *Server) openPersistentDomains(mediaLocations []string, chatSettings config.ChatSettings) error {
	// Personas open first: a new session inherits the last-used persona, so the
	// table has to be readable before the chat log reconciles startup.
	personaStore, err := persona.OpenWithDatabase(s.store.Datastore())
	if err != nil {
		return err
	}
	s.personas = personaStore

	chatLog, err := chat.OpenMessageLogWithDatabase(s.store.Datastore())
	if err != nil {
		_ = personaStore.Close()
		return err
	}
	if _, err := chatLog.ReconcileStartup(chatSettings.StartupBehavior, chatSettings.KeepUnsavedOnExit); err != nil {
		_ = chatLog.Close()
		_ = personaStore.Close()
		return err
	}
	s.chatLog = chatLog
	s.chatWorkspace = chatapp.NewWorkspace(s.lifecycleCtx, chatLog, s.autopilotActive)

	patternLibrary, err := patterns.OpenWithDatabase(s.store.Datastore())
	if err != nil {
		_ = chatLog.Close()
		_ = personaStore.Close()
		return err
	}
	s.patterns = patternLibrary

	mediaCatalog, err := media.OpenWithDatabase(s.store.Datastore(), s.logger)
	if err != nil {
		_ = patternLibrary.Close()
		_ = chatLog.Close()
		_ = personaStore.Close()
		return err
	}
	removed, err := mediaCatalog.RetainLocations(context.Background(), mediaLocations)
	if err != nil {
		_ = mediaCatalog.Close()
		_ = patternLibrary.Close()
		_ = chatLog.Close()
		_ = personaStore.Close()
		return fmt.Errorf("reconcile media catalog locations: %w", err)
	}
	if removed > 0 {
		s.logger.Info("removed media outside configured locations", "video_count", removed)
	}
	s.media = mediaCatalog
	s.mediaSync = newMediaSyncRuntime(s)
	return nil
}

func (s *Server) configureVoice(settings config.VoiceSettings, locale, executablePath, dataDir string) {
	s.voiceExecutable = executablePath
	s.voiceDataDir = dataDir
	s.voice = newVoiceManagerWithLocale(settings, locale, executablePath, dataDir)
}

func (s *Server) requestLifecycleContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(s.lifecycleCtx)
	stopParentWatch := context.AfterFunc(parent, cancel)
	return ctx, func() {
		stopParentWatch()
		cancel()
	}
}

// Handler returns the HTTP handler for use by net/http servers and tests.
func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) routes(mux *http.ServeMux) {
	s.auditRoutes(mux)
	s.publicShellRoutes(mux)
	s.authenticationRoutes(mux)
	s.networkRoutes(mux)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/state", s.handleState)
	s.controllerRoutes(mux)
	s.settingsAndUpdateRoutes(mux)
	mux.HandleFunc("POST /api/host/path-picker", s.handleHostPathPicker)
	s.personalizationRoutes(mux)
	s.personaRoutes(mux)
	mux.HandleFunc("GET /api/diagnostics/prompt-composition", s.handlePromptComposition)
	mux.HandleFunc("GET /api/diagnostics/report", s.handleDiagnosticReport)
	mux.HandleFunc("GET /api/diagnostics/chat-failures", s.handleChatFailures)
	mux.HandleFunc("GET /api/diagnostics/chat-failures/{id}", s.handleChatFailures)
	mux.HandleFunc("POST /api/diagnostics/chat-test", s.handleProductionChatTest)
	s.llmRoutes(mux)
	s.chatRoutes(mux)
	mux.HandleFunc("GET /api/transport/diagnostics", s.handleTransportDiagnostics)
	mux.HandleFunc("GET /api/transport/cloud/diagnostics", s.handleCloudDiagnostics)
	mux.HandleFunc("POST /api/transport/cloud/check", s.handleCloudConnectionCheck)
	mux.HandleFunc("POST /api/transport/cloud/connect", s.handleCloudConnect)
	mux.HandleFunc("POST /api/transport/cloud/disconnect", s.handleCloudDisconnect)
	mux.HandleFunc("GET /api/transport/cloud/state", s.handleCloudState)
	mux.HandleFunc("GET /api/transport/cloud/events", s.handleCloudEvents)
	mux.HandleFunc("POST /api/transport/cloud/stop", s.handleCloudStop)
	mux.HandleFunc("GET /api/transport/bluetooth/diagnostics", s.handleBluetoothDiagnostics)
	mux.HandleFunc("GET /api/transport/bluetooth/status", s.handleBluetoothStatus)
	mux.HandleFunc("POST /api/transport/bluetooth/status", s.handleBluetoothStatus)
	mux.HandleFunc("POST /api/transport/bluetooth/connect", s.handleBluetoothConnect)
	mux.HandleFunc("POST /api/transport/bluetooth/disconnect", s.handleBluetoothDisconnect)
	mux.HandleFunc("GET /api/transport/bluetooth/commands", s.handleBluetoothCommands)
	mux.HandleFunc("POST /api/transport/bluetooth/ack", s.handleBluetoothAck)
	mux.HandleFunc("POST /api/transport/bluetooth/check", s.handleBluetoothConnectionCheck)
	mux.HandleFunc("GET /api/transport/bluetooth/state", s.handleBluetoothState)
	mux.HandleFunc("GET /api/transport/bluetooth/events", s.handleBluetoothEvents)
	mux.HandleFunc("POST /api/transport/bluetooth/stop", s.handleBluetoothStop)
	s.intifaceRoutes(mux)
	s.deviceRoutes(mux)
	s.nativeBluetoothRoutes(mux)
	s.handyConnectionRoutes(mux)
	mux.HandleFunc("GET /api/motion/state", s.handleMotionState)
	mux.HandleFunc("GET /api/motion/events", s.handleMotionEvents)
	s.motionLabRoutes(mux)
	mux.HandleFunc("POST /api/motion/start", s.handleMotionStart)
	mux.HandleFunc("POST /api/motion/target", s.handleMotionTarget)
	mux.HandleFunc("POST /api/motion/quick", s.handleMotionQuick)
	s.motionControlRoutes(mux)
	mux.HandleFunc("GET /api/modes", s.handleModesGet)
	mux.HandleFunc("POST /api/modes/start", s.handleModeStart)
	mux.HandleFunc("POST /api/modes/stop", s.handleModeStop)
	mux.HandleFunc("PUT /api/modes/freestyle/preferences", s.handleFreestylePreferences)
	mux.HandleFunc("PUT /api/modes/autopilot/preferences", s.handleAutopilotPreferences)
	mux.HandleFunc("PUT /api/modes/autopilot/arc", s.handleAutopilotArc)
	s.libraryRoutes(mux)
	s.mediaRoutes(mux)
	s.remoteRoutes(mux)
	s.voiceRoutes(mux)
	s.setupRoutes(mux)
	s.traceRoutes(mux)
}

func (s *Server) settingsAndUpdateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("PATCH /api/settings", s.handlePatchSettings)
	mux.HandleFunc("PUT /api/settings/labs", s.handleSetLabsEnabled)
	mux.HandleFunc("PUT /api/settings/llm-motion-mode", s.handlePutLLMMotionMode)
	mux.HandleFunc("GET /api/update", s.handleUpdateStatus)
	mux.HandleFunc("PUT /api/settings/device/connection-key", s.handlePutConnectionKey)
	mux.HandleFunc("PATCH /api/settings/device", s.handlePatchDeviceOptions)
	mux.HandleFunc("PUT /api/settings/server", s.handlePutServerPort)
	mux.HandleFunc("POST /api/settings/reset", s.handleSettingsReset)
}

// errOriginalCreativeHidden refuses the retired mode until Settings offers it.
var errOriginalCreativeHidden = errors.New("turn on the original Creative mode in Settings > Chat > Conversation first")

// llmMotionModeRequest is the Chat motion card: the mode, plus the two Pattern
// library options that only that mode reads.
type llmMotionModeRequest struct {
	Mode                 string `json:"mode"`
	AreaFocus            *bool  `json:"area_focus,omitempty"`
	ExperimentalPatterns *bool  `json:"experimental_patterns,omitempty"`
}

func (body llmMotionModeRequest) apply(current config.Settings) (next config.Settings, modeChanged bool, err error) {
	if body.Mode == config.LLMMotionModeDynamic && !current.LLM.OriginalCreativeMode {
		return current, false, errOriginalCreativeHidden
	}
	modeChanged = current.LLM.MotionGenerationMode != body.Mode
	current.LLM.MotionGenerationMode = body.Mode
	capabilities := current.LLM.Capabilities()
	capabilities.Motion = body.Mode != config.LLMMotionModeOff
	if body.Mode == config.LLMMotionModePattern {
		capabilities.Patterns = true
	}
	if body.AreaFocus != nil {
		capabilities.AreaFocus = *body.AreaFocus
	}
	if body.ExperimentalPatterns != nil {
		capabilities.ExperimentalPatterns = *body.ExperimentalPatterns
	}
	current.LLM.MotionCapabilities = &capabilities
	next, err = config.NormalizeSettings(current)
	return next, modeChanged, err
}

func (s *Server) handlePutLLMMotionMode(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var body llmMotionModeRequest
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	body.Mode = strings.ToLower(strings.TrimSpace(body.Mode))
	if body.Mode != config.LLMMotionModeDynamic && body.Mode != config.LLMMotionModePattern && body.Mode != config.LLMMotionModeLayered && body.Mode != config.LLMMotionModeCreativeV2 && body.Mode != config.LLMMotionModeOff {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unknown LLM motion generation mode %q", body.Mode))
		return
	}
	var updateErr error
	modeChanged := false
	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		var next config.Settings
		next, modeChanged, updateErr = body.apply(current)
		return next, updateErr
	})
	if updateErr != nil {
		writeError(w, http.StatusBadRequest, updateErr)
		return
	}
	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, errors.New("LLM motion mode could not be saved"))
		return
	}
	// A new mode replaces the running plan. The Pattern library options apply
	// from the next decision without stopping it.
	if s.modes != nil && modeChanged {
		s.modes.Stop("llm_motion_mode_changed")
	}
	payload := map[string]any{"settings": s.clientSettings(r, saved.Public()), "mode": saved.LLM.MotionGenerationMode}
	status := http.StatusOK
	if runtimeErr != nil {
		status = http.StatusBadGateway
		payload["error"] = "LLM motion mode was saved, but the active runtime could not apply it"
	}
	writeJSON(w, status, payload)
}

func newUpdateChecker(runtime Runtime, version VersionInfo) *updatecheck.Checker {
	return updatecheck.New(updatecheck.Options{
		CurrentVersion: version.Version,
		Endpoint:       runtime.UpdateReleaseAPIURL,
		HTTPClient:     runtime.UpdateHTTPClient,
	})
}

func (s *Server) llmRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/llm/status", s.handleLLMStatus)
	s.cloudPlanningRoutes(mux)
	s.modelConnectionRoutes(mux)
	mux.HandleFunc("POST /api/llm/local/test", s.handleSetupLocalModelTest)
	mux.HandleFunc("POST /api/llm/load", s.handleLLMLoad)
	mux.HandleFunc("POST /api/llm/unload", s.handleLLMUnload)
	mux.HandleFunc("GET /api/llm/duplicates", s.handleManagedLLMDuplicates)
	mux.HandleFunc("POST /api/llm/duplicates/terminate", s.handleTerminateManagedLLMDuplicates)
	mux.HandleFunc("GET /api/llm/runtime", s.handleManagedLLMRuntime)
	mux.HandleFunc("POST /api/llm/runtime/build", s.handleBuildManagedLLMRuntime)
	mux.HandleFunc("DELETE /api/llm/runtime/build", s.handleCancelManagedLLMRuntimeBuild)
	mux.HandleFunc("GET /api/llm/models", s.handleLLMModels)
	mux.HandleFunc("DELETE /api/llm/models/{id}", s.handleDeleteLLMModel)
	mux.HandleFunc("POST /api/llm/models/{id}/template-fix", s.handleLLMModelTemplateFix)
	mux.HandleFunc("GET /api/llm/model-check", s.handleModelCheck)
	mux.HandleFunc("POST /api/llm/model-check", s.handleStartModelCheck)
	mux.HandleFunc("DELETE /api/llm/model-check", s.handleCancelModelCheck)
	mux.HandleFunc("GET /api/llm/ollama/models", s.handleOllamaModels)
	mux.HandleFunc("POST /api/llm/ollama/scan", s.handleOllamaScan)
	mux.HandleFunc("POST /api/llm/imports/ollama", s.handleOllamaImport)
	mux.HandleFunc("POST /api/llm/imports/gguf", s.handleGGUFImport)
	mux.HandleFunc("POST /api/llm/imports/catalog", s.handleCatalogDownload)
	mux.HandleFunc("GET /api/llm/catalog", s.handleLLMCatalog)
	mux.HandleFunc("GET /api/llm/imports/{id}", s.handleLLMImport)
	mux.HandleFunc("DELETE /api/llm/imports/{id}", s.handleCancelLLMImport)
}

func (s *Server) personalizationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/memory", s.handleMemoryGet)
	mux.HandleFunc("POST /api/memory", s.handleMemoryAdd)
	mux.HandleFunc("POST /api/memory/enabled", s.handleMemorySetEnabled)
	mux.HandleFunc("POST /api/memory/clear", s.handleMemoryClear)
	mux.HandleFunc("PATCH /api/memory/{id}", s.handleMemoryPatchItem)
	mux.HandleFunc("DELETE /api/memory/{id}", s.handleMemoryRemove)
	mux.HandleFunc("GET /api/prompt-sets", s.handlePromptSetsGet)
	mux.HandleFunc("POST /api/prompt-sets", s.handlePromptSetCreate)
	mux.HandleFunc("PUT /api/prompt-sets/{id}", s.handlePromptSetUpdate)
	mux.HandleFunc("DELETE /api/prompt-sets/{id}", s.handlePromptSetDelete)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   serviceName,
		"version":   s.version.Version,
		"commit":    s.version.Commit,
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	settings, status := s.store.PublicSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"service":        serviceName,
		"version":        s.version.Version,
		"commit":         s.version.Commit,
		"uptime_seconds": int64(time.Since(s.started).Seconds()),
		"stop_sequence":  s.stopSequence.Load(),
		"ui":             "embedded",
		"settings": map[string]any{
			"source":         status.Source,
			"using_defaults": status.UsingDefaults,
			"recovered":      status.Recovered,
			"migrated":       status.Migrated,
			"imported":       status.Imported,
			"version":        settings.Version,
		},
		"features": map[string]string{
			"accounts":  "sessions_profiles_and_gui",
			"chat":      "local_llm_streaming",
			"library":   "patterns_programs_authoring_media",
			"motion":    "manual",
			"transport": "cloud_rest_browser_bluetooth_intiface_coyote_manual",
			"voice":     "optional_worker_protocol_v1",
		},
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.observations.settingsMu.Lock()
	settings, status := s.store.PublicSnapshot()
	observation := s.observationStamp()
	s.observations.settingsMu.Unlock()
	settings, status = s.clientSettings(r, settings), s.clientLoadStatus(r, status)
	transportDiagnostics := s.clientTransportDiagnostics(r, s.transport.Diagnostics())
	writeJSON(w, http.StatusOK, map[string]any{
		"observation":    observation,
		"service":        serviceName,
		"version":        s.version.Version,
		"commit":         s.version.Commit,
		"uptime_seconds": int64(time.Since(s.started).Seconds()),
		"stop_sequence":  s.stopSequence.Load(),
		"data_dir":       status.DataDir,
		"settings_path":  status.SettingsPath,
		"datastore_path": status.DatastorePath,
		"settings":       settings,
		"settings_status": map[string]any{
			"source":                   status.Source,
			"using_defaults":           status.UsingDefaults,
			"recovered":                status.Recovered,
			"migrated":                 status.Migrated,
			"imported":                 status.Imported,
			"message":                  status.Message,
			"loaded_at":                status.LoadedAt,
			"datastore_recovered_path": status.DatastoreRecoveredPath,
			"legacy_settings_path":     status.LegacySettingsPath,
			"legacy_archived_path":     status.LegacyArchivedPath,
		},
		"features": map[string]string{
			"accounts":  "sessions_profiles_and_gui",
			"chat":      "local_llm_streaming",
			"library":   "patterns_programs_authoring_media",
			"motion":    "manual",
			"transport": "cloud_rest_browser_bluetooth_intiface_manual",
			"voice":     "optional_worker_protocol_v1",
		},
		"llm":                        s.clientLLMState(r),
		"controller":                 s.controllerState(r),
		"capabilities":               s.capabilities(r),
		"memory":                     s.memoryState(r.Context()),
		"modes":                      s.modes.Status(),
		"motion_review":              s.motionReview.snapshot(),
		"voice":                      s.clientVoiceState(r),
		"chat":                       s.chatState(r.Context()),
		"library":                    s.libraryState(r.Context()),
		"media":                      s.clientMediaState(r),
		"motion":                     s.clientMotionState(r),
		"motion_simulated":           s.motion.simulated,
		"labs_enabled":               settings.Labs.Enabled,
		"transport":                  transportDiagnostics,
		"cloud_transport":            s.clientTransportDiagnostics(r, s.cloudDiagnostics()),
		"bluetooth_transport":        s.clientTransportDiagnostics(r, s.bluetoothDiagnostics()),
		"bluetooth_bridge":           s.clientBluetoothSnapshot(r),
		"intiface_transport":         s.clientIntifaceSnapshot(r),
		"coyote_transport":           s.clientCoyoteSnapshot(r),
		"autoblow_transport":         s.clientAutoblowSnapshot(r),
		"native_bluetooth_transport": s.nativeBluetoothSnapshot(),
		"handy_connections":          s.handyConnectionSnapshots(),
		"trace":                      s.traces.Summary(),
	})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, status := s.store.Snapshot()
	response := map[string]any{
		"settings": s.clientSettings(r, settings.Public()),
		"status":   s.clientLoadStatus(r, status),
	}
	if s.capabilities(r).ConfigureHost {
		response["credential_revision"] = s.credentialRevision(settings)
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}

	var update config.SettingsUpdate
	if err := decodeJSON(r, &update); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.saveFormSettings(w, r, func(current config.Settings) (config.Settings, error) { return current.ApplyUpdate(update) })
}

func (s *Server) handlePatchSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var patch config.SettingsPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.saveFormSettings(w, r, func(current config.Settings) (config.Settings, error) {
		if patch.ChangesCredential() {
			_, status := s.store.Snapshot()
			if !s.credentialRevisionMatches(patch.CredentialRevision, current, status.LoadedAt) {
				return current, config.ErrSettingsConflict
			}
		}
		return current.ApplyPatch(patch)
	})
}

func (s *Server) saveFormSettings(w http.ResponseWriter, r *http.Request, apply func(config.Settings) (config.Settings, error)) {
	var updateErr error
	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		var next config.Settings
		next, updateErr = apply(current)
		return next, updateErr
	})
	if updateErr != nil {
		status := http.StatusBadRequest
		if errors.Is(updateErr, config.ErrSettingsConflict) {
			status = http.StatusConflict
		}
		writeError(w, status, updateErr)
		return
	}
	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, errors.New("settings could not be saved"))
		return
	}

	_, status := s.store.Snapshot()
	payload := map[string]any{
		"settings": saved.Public(),
		"status":   status,
	}
	responseStatus := http.StatusOK
	if runtimeErr != nil {
		responseStatus = http.StatusBadGateway
		payload["error"] = "settings were saved, but the active runtime could not apply them"
	}
	writeJSON(w, responseStatus, payload)
}

func (s *Server) handlePutConnectionKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}

	var update struct {
		ConnectionKey string `json:"connection_key"`
	}
	if err := decodeJSON(r, &update); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	update.ConnectionKey = strings.TrimSpace(update.ConnectionKey)
	if update.ConnectionKey == "" {
		writeError(w, http.StatusBadRequest, errors.New("connection key is required"))
		return
	}

	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		current.Device.HandyConnectionKey = update.ConnectionKey
		return current, nil
	})
	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, errors.New("connection key could not be saved"))
		return
	}

	_, status := s.store.Snapshot()
	payload := map[string]any{
		"settings": saved.Public(),
		"status":   status,
	}
	responseStatus := http.StatusOK
	if runtimeErr != nil {
		responseStatus = http.StatusBadGateway
		payload["error"] = "connection key was saved, but the active device runtime could not be stopped"
	}
	writeJSON(w, responseStatus, payload)
}

func (s *Server) handleTransportDiagnostics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.clientTransportDiagnostics(r, s.transport.Diagnostics()))
}

func (s *Server) handleTraceExport(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.currentTraceExport())
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := cleanAssetName(r.URL.Path)
	// Missing API routes must not look like successful calls by returning the
	// SPA document, including development endpoints absent from public builds.
	if name == "api" || strings.HasPrefix(name, "api/") {
		writeError(w, http.StatusNotFound, errors.New("API endpoint not found"))
		return
	}
	if hashedBrowserAsset.MatchString(name) {
		if data, err := s.assets.representation(s.static, name, compressibleAsset(name) && acceptsGzip(r.Header.Values("Accept-Encoding"))); err == nil {
			w.Header().Add("Vary", "Accept-Encoding")
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Set("ETag", data.etag)
			if data.encoding != "" {
				w.Header().Set("Content-Encoding", data.encoding)
			}
			setStaticHeaders(w, name)
			serveBoundedContent(w, r, name, time.Time{}, bytes.NewReader(data.bytes))
			return
		}
	}
	data, err := fs.ReadFile(s.static, name)
	if err != nil {
		if strings.Contains(path.Base(name), ".") {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
		data, err = fs.ReadFile(s.static, name)
		if err != nil {
			http.Error(w, "embedded UI is unavailable", http.StatusInternalServerError)
			return
		}
	}

	if name == "index.html" {
		w.Header().Set("Cache-Control", "no-store")
	}
	if name == "index.html" && requestInterface(r) == accounts.InterfaceRemote {
		data = bytes.Replace(data, []byte("<html"), []byte(`<html data-application-interface="remote"`), 1)
	}
	setStaticHeaders(w, name)
	serveBoundedContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func cleanAssetName(urlPath string) string {
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name == "." || name == "" {
		return "index.html"
	}
	return name
}

func setStaticHeaders(w http.ResponseWriter, name string) {
	w.Header().Set("X-Content-Type-Options", "nosniff")

	switch path.Ext(name) {
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		status = http.StatusInternalServerError
		data = []byte(`{"error":"response could not be encoded"}`)
	}
	data = append(data, '\n')

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{
		"error": err.Error(),
	})
}

func decodeJSON(r *http.Request, target any) error {
	data, err := readJSONBody(r)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode JSON request: %w", err)
	}
	var extra struct{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("decode JSON request: multiple JSON values are not allowed")
	}
	return nil
}

func readJSONBody(r *http.Request) ([]byte, error) {
	defer func() {
		_ = r.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("decode JSON request: %w", err)
	}
	if len(data) > maxJSONBodyBytes {
		return nil, fmt.Errorf("decode JSON request: body exceeds %d bytes", maxJSONBodyBytes)
	}
	return data, nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(data)
	r.bytes += n
	return n, err
}

func (r *statusRecorder) Flush() {
	_ = r.FlushError()
}

func (r *statusRecorder) FlushError() error {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return http.NewResponseController(r.ResponseWriter).Flush()
}

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(recorder, r)

		logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"bytes", recorder.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func protectBrowserRequests(allowedHosts []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin, Sec-Fetch-Site, Sec-Fetch-Mode, Sec-Fetch-Dest")
		if isBrowserRequest(r) && (!isAllowedBrowserHost(r.Host, allowedHosts) || (!isSameOriginBrowserRequest(r) && !isTopLevelPageNavigation(r))) {
			rejectRequest(w, r, http.StatusForbidden, errors.New("browser requests must use an allowed MagicHandy origin"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isTopLevelPageNavigation admits safe page loads from links on other sites or
// MagicHandy ports. The browser shows the public shell without giving the
// linking page access to it. API calls, form posts, embedded frames and fetches
// still require the same origin; the caller separately checks the allowed Host.
func isTopLevelPageNavigation(r *http.Request) bool {
	header := func(name string) string { return strings.ToLower(strings.TrimSpace(r.Header.Get(name))) }
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") &&
		r.Header.Get("Origin") == "" &&
		(header("Sec-Fetch-Site") == "same-site" || header("Sec-Fetch-Site") == "cross-site") &&
		header("Sec-Fetch-Mode") == "navigate" &&
		header("Sec-Fetch-Dest") == "document"
}

func isAllowedBrowserHost(host string, allowedHosts []string) bool {
	if len(allowedHosts) == 0 {
		return isLoopbackHost(host)
	}
	host = hostWithoutPort(host)
	for _, allowed := range allowedHosts {
		if strings.EqualFold(host, hostWithoutPort(allowed)) {
			return true
		}
	}
	return false
}

func hostWithoutPort(hostPort string) string {
	host := strings.TrimSpace(hostPort)
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	return strings.Trim(strings.ToLower(host), "[]")
}

func isBrowserRequest(r *http.Request) bool {
	return r.Header.Get("Origin") != "" ||
		r.Header.Get("Sec-Fetch-Site") != "" ||
		r.Header.Get("Sec-Fetch-Mode") != "" ||
		r.Header.Get("Sec-Fetch-Dest") != ""
}
