package config

import "strings"

const (
	// VoiceASRProviderLocal selects MagicHandy's managed speech.cpp ASR runner
	// (Cohere Transcribe 2.0 or Parakeet v3 Q8 with bundled Silero VAD).
	VoiceASRProviderLocal = "speech_local"

	// ASRLocalModelCohere2Q4 selects Cohere Transcribe 2.0 (2.1B Q4_K, Apache-2.0):
	// highest conversational accuracy and full coverage of all 5 MagicHandy locales.
	ASRLocalModelCohere2Q4 = "cohere_transcribe_2_q4"
	// ASRLocalModelParakeetV3Q8 selects Parakeet TDT 0.6B v3 (Q8_0, CC-BY-4.0):
	// compact, low-latency option covering European languages (en, es, pt).
	ASRLocalModelParakeetV3Q8 = "parakeet_v3_q8"

	// DefaultASRLocalModel is the high-accuracy default for new speech_local installs.
	DefaultASRLocalModel = ASRLocalModelCohere2Q4

	// ASRDeviceAuto lets speech.cpp choose Vulkan GPU when available or CPU otherwise.
	ASRDeviceAuto = "auto"
	// ASRDeviceGPU selects Vulkan GPU acceleration (NVIDIA, AMD, or Intel).
	ASRDeviceGPU = "gpu"
	// ASRDeviceCPU keeps ASR in system RAM so GPU VRAM stays free for local LLM and TTS.
	ASRDeviceCPU = "cpu"

	// ASRLanguageAuto delegates language detection to the ASR model.
	ASRLanguageAuto = "auto"

	// VoiceInputProcessingAuto disables browser noise suppression/AGC automatically
	// when a virtual denoiser microphone (such as NVIDIA Broadcast) is active.
	VoiceInputProcessingAuto = "auto"
	// VoiceInputProcessingBrowser always requests browser WebRTC noise/gain/echo processing.
	VoiceInputProcessingBrowser = "browser"
	// VoiceInputProcessingRaw disables browser noise/gain/echo processing for external denoisers.
	VoiceInputProcessingRaw = "raw"
)

// VoiceSettings configures the optional voice worker processes (ADR 0003).
// Voice is off by default; first-party and custom workers all speak the
// versioned protocol. Paths are not secrets — the same trust model as other
// optional local worker executables.
type VoiceSettings struct {
	Enabled     bool   `json:"enabled"`
	TTSProvider string `json:"tts_provider"`
	ASRProvider string `json:"asr_provider"`

	// The raw command fields remain the lossless custom-provider escape hatch
	// and act as explicit worker-binary overrides for first-party providers.
	TTSWorkerPath string   `json:"tts_worker_path,omitempty"`
	TTSWorkerArgs []string `json:"tts_worker_args,omitempty"`
	ASRWorkerPath string   `json:"asr_worker_path,omitempty"`
	ASRWorkerArgs []string `json:"asr_worker_args,omitempty"`

	ElevenLabsVoiceID  string             `json:"elevenlabs_voice_id,omitempty"`
	ElevenLabsModelID  string             `json:"elevenlabs_model_id,omitempty"`
	ElevenLabsDelivery ElevenLabsDelivery `json:"elevenlabs_delivery"`

	TTSAutoLaunch     bool   `json:"tts_auto_launch"`
	TTSBaseURL        string `json:"tts_base_url,omitempty"`
	TTSModel          string `json:"tts_model,omitempty"`
	TTSVoice          string `json:"tts_voice,omitempty"`
	TTSResponseFormat string `json:"tts_response_format,omitempty"`
	TTSHealthPath     string `json:"tts_health_path,omitempty"`
	TTSModuleRoot     string `json:"tts_module_root,omitempty"`
	TTSServerPort     int    `json:"tts_server_port,omitempty"`
	TTSReferenceWAV   string `json:"tts_reference_wav,omitempty"`
	TTSReferenceText  string `json:"tts_reference_text,omitempty"`
	TTSLanguage       string `json:"tts_language,omitempty"`
	TTSDevice         string `json:"tts_device,omitempty"`
	TTSSeed           uint32 `json:"tts_seed"`
	TTSSeedMode       string `json:"tts_seed_mode"`
	TTSTonePreset     string `json:"tts_tone_preset"`
	TTSTonePrompt     string `json:"tts_tone_prompt,omitempty"`

	ParakeetServerPath   string `json:"parakeet_server_path,omitempty"`
	ParakeetModelPath    string `json:"parakeet_model_path,omitempty"`
	ParakeetServerPort   int    `json:"parakeet_port,omitempty"`
	ParakeetSource       string `json:"parakeet_source"`
	ASRLocalModel        string `json:"asr_local_model,omitempty"`
	ASRDevice            string `json:"asr_device,omitempty"`
	ASRLanguage          string `json:"asr_language,omitempty"`
	ASRBaseURL           string `json:"asr_base_url,omitempty"`
	ASRModel             string `json:"asr_model,omitempty"`
	InputMode            string `json:"input_mode"`
	InputSensitivity     int    `json:"input_sensitivity"`
	InputSilenceMillis   int    `json:"input_silence_ms"`
	InputNoiseSuppress   bool   `json:"input_noise_suppression"`
	InputAudioProcessing string `json:"input_audio_processing,omitempty"`

	// SpeakReplies enqueues each displayed chat reply to the running TTS
	// worker in lockstep (ADR 0003: a spoken reply is always also shown).
	SpeakReplies bool `json:"speak_replies"`
	// ChatSpeechPolicy controls whether a new interactive message interrupts
	// pending speech. This matters when TTS and the LLM share one local GPU.
	ChatSpeechPolicy string `json:"chat_speech_policy"`
	// ElevenLabsAPIKey is a private credential like the Handy connection
	// key: stored at rest, handed to the TTS worker process only via a
	// private environment variable, never returned by any read API.
	ElevenLabsAPIKey string `json:"elevenlabs_api_key,omitempty"`
	// OpenAITTSAPIKey is an optional bearer credential for a compatible
	// endpoint. Managed loopback modules leave it empty.
	OpenAITTSAPIKey string `json:"openai_tts_api_key,omitempty"`
}

// PublicVoiceSettings is the API-safe voice view; the ElevenLabs key is
// reduced to a set/unset flag.
type PublicVoiceSettings struct {
	Enabled           bool     `json:"enabled"`
	TTSProvider       string   `json:"tts_provider"`
	ASRProvider       string   `json:"asr_provider"`
	TTSWorkerPath     string   `json:"tts_worker_path,omitempty"`
	TTSWorkerArgs     []string `json:"tts_worker_args,omitempty"`
	ASRWorkerPath     string   `json:"asr_worker_path,omitempty"`
	ASRWorkerArgs     []string `json:"asr_worker_args,omitempty"`
	SpeakReplies      bool     `json:"speak_replies"`
	ChatSpeechPolicy  string   `json:"chat_speech_policy"`
	ElevenLabsVoiceID string   `json:"elevenlabs_voice_id,omitempty"`
	ElevenLabsModelID string   `json:"elevenlabs_model_id,omitempty"`
	// ElevenLabsDelivery is public: it holds no credential.
	ElevenLabsDelivery   ElevenLabsDelivery `json:"elevenlabs_delivery"`
	TTSAutoLaunch        bool               `json:"tts_auto_launch"`
	TTSBaseURL           string             `json:"tts_base_url,omitempty"`
	TTSModel             string             `json:"tts_model,omitempty"`
	TTSVoice             string             `json:"tts_voice,omitempty"`
	TTSResponseFormat    string             `json:"tts_response_format,omitempty"`
	TTSHealthPath        string             `json:"tts_health_path,omitempty"`
	TTSModuleRoot        string             `json:"tts_module_root,omitempty"`
	TTSServerPort        int                `json:"tts_server_port,omitempty"`
	TTSReferenceWAV      string             `json:"tts_reference_wav,omitempty"`
	TTSReferenceText     string             `json:"tts_reference_text,omitempty"`
	TTSLanguage          string             `json:"tts_language,omitempty"`
	TTSDevice            string             `json:"tts_device,omitempty"`
	TTSSeed              uint32             `json:"tts_seed"`
	TTSSeedMode          string             `json:"tts_seed_mode"`
	TTSTonePreset        string             `json:"tts_tone_preset"`
	TTSTonePrompt        string             `json:"tts_tone_prompt,omitempty"`
	ParakeetServerPath   string             `json:"parakeet_server_path,omitempty"`
	ParakeetModelPath    string             `json:"parakeet_model_path,omitempty"`
	ParakeetServerPort   int                `json:"parakeet_port,omitempty"`
	ParakeetSource       string             `json:"parakeet_source"`
	ASRLocalModel        string             `json:"asr_local_model,omitempty"`
	ASRDevice            string             `json:"asr_device,omitempty"`
	ASRLanguage          string             `json:"asr_language,omitempty"`
	ASRBaseURL           string             `json:"asr_base_url,omitempty"`
	ASRModel             string             `json:"asr_model,omitempty"`
	InputMode            string             `json:"input_mode"`
	InputSensitivity     int                `json:"input_sensitivity"`
	InputSilenceMillis   int                `json:"input_silence_ms"`
	InputNoiseSuppress   bool               `json:"input_noise_suppression"`
	InputAudioProcessing string             `json:"input_audio_processing,omitempty"`
	ElevenLabsKeySet     bool               `json:"elevenlabs_key_set"`
	OpenAITTSKeySet      bool               `json:"openai_tts_key_set"`
}

// VoiceUpdate is the API write payload for voice settings. A nil API key
// keeps the stored secret; ClearElevenLabsKey removes it.
type VoiceUpdate struct {
	Enabled           bool     `json:"enabled"`
	TTSProvider       string   `json:"tts_provider"`
	ASRProvider       string   `json:"asr_provider"`
	TTSWorkerPath     string   `json:"tts_worker_path"`
	TTSWorkerArgs     []string `json:"tts_worker_args"`
	ASRWorkerPath     string   `json:"asr_worker_path"`
	ASRWorkerArgs     []string `json:"asr_worker_args"`
	SpeakReplies      bool     `json:"speak_replies"`
	ChatSpeechPolicy  *string  `json:"chat_speech_policy,omitempty"`
	ElevenLabsVoiceID string   `json:"elevenlabs_voice_id"`
	ElevenLabsModelID string   `json:"elevenlabs_model_id"`
	// ElevenLabsDelivery replaces the saved delivery when present; omitted
	// keeps it, so older full-replacement clients do not reset it.
	ElevenLabsDelivery   *ElevenLabsDelivery `json:"elevenlabs_delivery,omitempty"`
	TTSAutoLaunch        *bool               `json:"tts_auto_launch,omitempty"`
	TTSBaseURL           string              `json:"tts_base_url"`
	TTSModel             string              `json:"tts_model"`
	TTSVoice             string              `json:"tts_voice"`
	TTSResponseFormat    string              `json:"tts_response_format"`
	TTSHealthPath        string              `json:"tts_health_path"`
	TTSModuleRoot        string              `json:"tts_module_root"`
	TTSServerPort        int                 `json:"tts_server_port"`
	TTSReferenceWAV      string              `json:"tts_reference_wav"`
	TTSReferenceText     string              `json:"tts_reference_text"`
	TTSLanguage          string              `json:"tts_language"`
	TTSDevice            string              `json:"tts_device"`
	TTSSeed              *uint32             `json:"tts_seed,omitempty"`
	TTSSeedMode          *string             `json:"tts_seed_mode,omitempty"`
	TTSTonePreset        *string             `json:"tts_tone_preset,omitempty"`
	TTSTonePrompt        *string             `json:"tts_tone_prompt,omitempty"`
	ParakeetServerPath   string              `json:"parakeet_server_path"`
	ParakeetModelPath    string              `json:"parakeet_model_path"`
	ParakeetServerPort   int                 `json:"parakeet_port"`
	ParakeetSource       *string             `json:"parakeet_source,omitempty"`
	ASRLocalModel        *string             `json:"asr_local_model,omitempty"`
	ASRDevice            *string             `json:"asr_device,omitempty"`
	ASRLanguage          *string             `json:"asr_language,omitempty"`
	ASRBaseURL           string              `json:"asr_base_url"`
	ASRModel             string              `json:"asr_model"`
	InputMode            *string             `json:"input_mode,omitempty"`
	InputSensitivity     *int                `json:"input_sensitivity,omitempty"`
	InputSilenceMillis   *int                `json:"input_silence_ms,omitempty"`
	InputNoiseSuppress   *bool               `json:"input_noise_suppression,omitempty"`
	InputAudioProcessing *string             `json:"input_audio_processing,omitempty"`
	ElevenLabsAPIKey     *string             `json:"elevenlabs_api_key,omitempty"`
	ClearElevenLabsKey   bool                `json:"clear_elevenlabs_key"`
	OpenAITTSAPIKey      *string             `json:"openai_tts_api_key,omitempty"`
	ClearOpenAITTSKey    bool                `json:"clear_openai_tts_key"`
}

// LocaleToASRLanguage converts a MagicHandy UI/chat locale into the short ISO
// language code accepted by speech.cpp models (en, es, pt, ja, zh).
func LocaleToASRLanguage(locale string) string {
	switch strings.ToLower(strings.TrimSpace(locale)) {
	case "en":
		return "en"
	case "es":
		return "es"
	case "pt", "pt-br":
		return "pt"
	case "ja":
		return "ja"
	case "zh", "zh-hans", "zh-cn":
		return "zh"
	default:
		return "en"
	}
}

// ResolveASRLanguage returns the ISO language hint to pass to speech.cpp for a
// given local model, returning "" when auto-detection should be used or when a
// model does not recognize the language (Parakeet v3 rejects ja/zh with HTTP 400).
func ResolveASRLanguage(voice VoiceSettings, fallbackLocale string) string {
	lang := strings.ToLower(strings.TrimSpace(voice.ASRLanguage))
	if lang == ASRLanguageAuto {
		return ""
	}
	if lang == "" {
		lang = LocaleToASRLanguage(fallbackLocale)
	}
	if voice.ASRLocalModel == ASRLocalModelParakeetV3Q8 && (lang == "ja" || lang == "zh") {
		return ""
	}
	return lang
}
