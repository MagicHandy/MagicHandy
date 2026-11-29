package config

import "fmt"

const (
	// LocaleEnglish is the default interface and prompt-catalog locale.
	LocaleEnglish = "en"
	// LocaleSpanish selects Spanish.
	LocaleSpanish = "es"
	// LocalePortugueseBrazil selects Brazilian Portuguese.
	LocalePortugueseBrazil = "pt-BR"
	// LocaleSimplifiedChinese selects Simplified Chinese.
	LocaleSimplifiedChinese = "zh-Hans"
	// LocaleJapanese selects Japanese.
	LocaleJapanese = "ja"
	// UpdateCheckAutomatic checks GitHub Releases after the UI connects.
	UpdateCheckAutomatic = "automatic"
	// UpdateCheckManual only contacts GitHub after an explicit user action.
	UpdateCheckManual = "manual"
	// NotificationCategoryApp stores routine command feedback in notification history.
	NotificationCategoryApp = "app"
	// NotificationCategorySystem stores core and device availability changes.
	NotificationCategorySystem = "system"
	// NotificationCategoryLibrary stores media scan and processing results.
	NotificationCategoryLibrary = "library"
	// NotificationCategoryVoice stores managed voice worker alerts.
	NotificationCategoryVoice = "voice"
	// NotificationCategoryUpdates stores available-release notices.
	NotificationCategoryUpdates = "updates"
)

// DefaultNotificationCategories keeps routine feedback and successful library
// work out of the bell while retaining operational and release alerts.
var DefaultNotificationCategories = []string{
	NotificationCategorySystem,
	NotificationCategoryVoice,
	NotificationCategoryUpdates,
}

// UISettings contains presentation preferences shared by every browser client.
type UISettings struct {
	EdgeKeyboard    *EdgeKeyboardSettings `json:"edge_keyboard,omitempty"`
	Locale          string                `json:"locale"`
	Theme           string                `json:"theme"`
	SetupCompleted  bool                  `json:"setup_completed"`
	UpdateCheckMode string                `json:"update_check_mode,omitempty"`
	// RuntimeUpdateMode is automatic when MagicHandy may install the llama.cpp
	// runtime its release pins as soon as it starts; manual only notifies.
	RuntimeUpdateMode      string   `json:"runtime_update_mode,omitempty"`
	NotificationCategories []string `json:"notification_categories"`
	// Omitted by older clients; nil retains the default visible shortcut.
	ShowRemoteNavigation *bool `json:"show_remote_navigation,omitempty"`
}

// IsSupportedLocale reports whether locale has bundled UI and prompt catalogs.
func IsSupportedLocale(locale string) bool {
	_, ok := PromptSetForLocale(locale)
	return ok
}

// PromptSetForLocale maps a supported reply locale to its built-in prompt set.
func PromptSetForLocale(locale string) (string, bool) {
	switch locale {
	case LocaleEnglish:
		return PromptSetMagicHandyMotionV1, true
	case LocaleSpanish:
		return PromptSetMagicHandyMotionV1ES, true
	case LocalePortugueseBrazil:
		return PromptSetMagicHandyMotionV1PTBR, true
	case LocaleSimplifiedChinese:
		return PromptSetMagicHandyMotionV1ZHHans, true
	case LocaleJapanese:
		return PromptSetMagicHandyMotionV1JA, true
	default:
		return "", false
	}
}

func validateUISettings(settings UISettings) error {
	if settings.EdgeKeyboard != nil {
		if err := settings.EdgeKeyboard.validate(); err != nil {
			return err
		}
	}
	if !oneOf(settings.Locale, LocaleEnglish, LocaleSpanish, LocalePortugueseBrazil, LocaleSimplifiedChinese, LocaleJapanese) {
		return fmt.Errorf("unknown UI locale %q", settings.Locale)
	}
	if !IsSupportedUITheme(settings.Theme) {
		return fmt.Errorf("unknown UI theme %q", settings.Theme)
	}
	if !oneOf(settings.UpdateCheckMode, UpdateCheckAutomatic, UpdateCheckManual) {
		return fmt.Errorf("unknown update check mode %q", settings.UpdateCheckMode)
	}
	if !oneOf(settings.RuntimeUpdateMode, UpdateCheckAutomatic, UpdateCheckManual) {
		return fmt.Errorf("unknown runtime update mode %q", settings.RuntimeUpdateMode)
	}
	seenCategories := make(map[string]struct{}, len(settings.NotificationCategories))
	for _, category := range settings.NotificationCategories {
		if !oneOf(category, NotificationCategoryApp, NotificationCategorySystem, NotificationCategoryLibrary, NotificationCategoryVoice, NotificationCategoryUpdates) {
			return fmt.Errorf("unknown notification category %q", category)
		}
		if _, duplicate := seenCategories[category]; duplicate {
			return fmt.Errorf("duplicate notification category %q", category)
		}
		seenCategories[category] = struct{}{}
	}
	return nil
}
