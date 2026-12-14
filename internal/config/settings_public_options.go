package config

func publicSettingsOptionHints() PublicSettingsOptionHints {
	return withFreestyleOptionHints(PublicSettingsOptionHints{
		LocalModelCapabilities: ModelCapabilityOptions(),
		DeviceOutputs:          []string{DeviceOutputNone, DeviceOutputHandy, DeviceOutputCoyote, DeviceOutputHandyCoyote},
		EstimFollowModes:       []string{EstimFollowStroke, EstimFollowSpeed, EstimFollowPosition},
		VibrationFollowModes:   []string{VibrationFollowSpeed, VibrationFollowDepth, VibrationFollowSteady},
		HSPDispatchOwners:      handyDispatchOwners(),
		APIApplicationIDSources: []string{
			ApplicationIDSourceBundled,
			ApplicationIDSourceDeveloperOverride,
		},
		MotionStyles: []string{
			MotionStyleGentle,
			MotionStyleBalanced,
			MotionStyleIntense,
		},
		HandyModels: []string{
			HandyModelOriginal,
			HandyModel2Standard,
			HandyModel2Pro,
		},
		AutopilotSpeechCadences: []string{
			AutopilotSpeechOff,
			AutopilotSpeechQuiet,
			AutopilotSpeechNatural,
			AutopilotSpeechTalkative,
		},
		AutopilotMotionCadences: []string{
			AutopilotMotionScaled,
		},
		AutopilotAuthorities: []string{
			AutopilotSpeechMotionChatOnly,
			AutopilotSpeechMotionStyle,
			AutopilotSpeechMotionFull,
		},
		DiagnosticsVerbosities: []string{
			DiagnosticsVerbosityNormal,
			DiagnosticsVerbosityDebug,
			DiagnosticsVerbosityTrace,
		},
		LLMProviders:  []string{LLMProviderLlamaCPP, LLMProviderOllama},
		LlamaCPPModes: []string{LlamaCPPModeManaged, LlamaCPPModeExternal},
		LLMManagedLoadPolicies: []string{
			LLMManagedLoadStartup,
			LLMManagedLoadOnDemand,
		},
		LlamaCPPContextSizes: LlamaCPPContextSizes(),
		LLMReasoningModes: []string{
			LLMReasoningOff,
			LLMReasoningAuto,
		},
		LLMMaxOutputTokens: []int{128, 256, 512, 1024},
		LLMMotionModes:     []string{LLMMotionModeDynamic, LLMMotionModePattern, LLMMotionModeLayered, LLMMotionModeCreativeV2, LLMMotionModeOff},
		LLMChatVoices:      LLMChatVoices(),
		LLMReplyLengths:    LLMReplyLengths(),
		LLMUserAnatomies: []string{
			LLMUserAnatomyPenis,
			LLMUserAnatomyVagina,
			LLMUserAnatomyCustom,
		},
		LLMReactionStyles: LLMReactionStyles(),
		PromptSets: []string{
			PromptSetMagicHandyMotionV1,
			PromptSetMagicHandyMotionV1ES,
			PromptSetMagicHandyMotionV1PTBR,
			PromptSetMagicHandyMotionV1ZHHans,
			PromptSetMagicHandyMotionV1JA,
		},
		TTSProviders:         voiceTTSProviderOptions(),
		ASRProviders:         []string{VoiceProviderNone, VoiceASRProviderLocal, VoiceASRProviderParakeet, VoiceASRProviderOpenAICompat, VoiceProviderCustom},
		ASRLocalModels:       []string{ASRLocalModelCohere2Q4, ASRLocalModelParakeetV3Q8},
		ASRDevices:           []string{ASRDeviceAuto, ASRDeviceGPU, ASRDeviceCPU},
		VoiceInputProcessing: []string{VoiceInputProcessingAuto, VoiceInputProcessingBrowser, VoiceInputProcessingRaw},
		ParakeetSources:      []string{ParakeetSourceApp, ParakeetSourceCustom},
		TTSDevices:           voiceTTSDeviceOptions(),
		TTSTonePresets:       TTSTonePresets(),
		ChatSpeechPolicies: []string{
			ChatSpeechInterrupt,
			ChatSpeechFinishCurrent,
		},
		ChatStartupBehaviors: []string{
			ChatStartupPrevious,
			ChatStartupNew,
		},
		Locales: []string{
			LocaleEnglish,
			LocaleSpanish,
			LocalePortugueseBrazil,
			LocaleSimplifiedChinese,
			LocaleJapanese,
		},
		Themes: SupportedUIThemes(),
	})
}

func withFreestyleOptionHints(hints PublicSettingsOptionHints) PublicSettingsOptionHints {
	hints.FreestyleFeels = []string{FreestyleFeelGentle, FreestyleFeelBalanced, FreestyleFeelIntense, FreestyleFeelCustom}
	hints.FreestyleAccents = []string{FreestyleAccentEven, FreestyleAccentTip, FreestyleAccentBase}
	hints.FreestyleShapes = []string{FreestyleShapeSteady, FreestyleShapeBuild, FreestyleShapeWaves, FreestyleShapeEdge, FreestyleShapeCooldown}
	return hints
}

func voiceTTSProviderOptions() []string {
	return []string{
		VoiceProviderNone,
		VoiceTTSProviderElevenLabs,
		VoiceTTSProviderFasterQwen,
		VoiceTTSProviderChatterbox,
		VoiceTTSProviderOpenAICompat,
		VoiceProviderCustom,
	}
}

func voiceTTSDeviceOptions() []string {
	return []string{TTSDeviceAuto, TTSDeviceCUDA, TTSDeviceCPU}
}

func handyDispatchOwners() []string {
	return []string{DispatchOwnerCloudREST, DispatchOwnerBrowserBluetooth, DispatchOwnerNativeBluetooth, DispatchOwnerIntiface}
}
