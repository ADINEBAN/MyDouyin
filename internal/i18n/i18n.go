// Package i18n provides offline, thread-safe, go:embed-backed
// internationalization for MyDouyin with Vietnamese (vi-VN) as the default
// language, plus English (en-US), Simplified Chinese (zh-CN), and Traditional
// Chinese (zh-Hant).
package i18n

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"douyin/internal/hant"
)

// Supported BCP-47 language tags.
const (
	LangVI   = "vi-VN"   // Vietnamese (default)
	LangEN   = "en-US"   // English
	LangZH   = "zh-CN"   // Simplified Chinese
	LangZHTW = "zh-Hant" // Traditional Chinese (converted from zh-CN)

	DefaultLanguage = LangVI
)

// LanguageOption describes a user-selectable language in Settings.
type LanguageOption struct {
	Code       string // Canonical language tag persisted in settings.json
	NativeName string // Displayed in its own script so users can always switch back
}

// PrimaryLanguages lists the three primary languages displayed first in the
// Settings dropdown.
var PrimaryLanguages = []LanguageOption{
	{Code: LangVI, NativeName: "Tiếng Việt"},
	{Code: LangEN, NativeName: "English"},
	{Code: LangZH, NativeName: "简体中文"},
}

// SupportedLanguages lists every selectable UI language including Traditional
// Chinese compatibility (#1866).
var SupportedLanguages = []LanguageOption{
	{Code: LangVI, NativeName: "Tiếng Việt"},
	{Code: LangEN, NativeName: "English"},
	{Code: LangZH, NativeName: "简体中文"},
	{Code: LangZHTW, NativeName: "繁體中文"},
}

type langID int32

const (
	langIDVI langID = iota
	langIDEN
	langIDZH
	langIDZHTW
)

var (
	currentLang atomic.Int32 // stores langID; zero value = langIDVI (DefaultLanguage)

	listenerMu sync.RWMutex
	listeners  []func(lang string)
)

// NormalizeLanguage maps legacy, short, or variant tags onto a canonical tag.
// An empty string resolves to DefaultLanguage (vi-VN) so fresh installs start
// in Vietnamese.
func NormalizeLanguage(tag string) string {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-"))) {
	case "", "vi", "vi-vn":
		return LangVI
	case "en", "en-us", "en-gb":
		return LangEN
	case "zh", "zh-cn", "zh-hans", "zh-sg":
		return LangZH
	case "zh-hant", "zh-tw", "zh-hk", "zh-mo":
		return LangZHTW
	default:
		return DefaultLanguage
	}
}

func tagToID(tag string) langID {
	switch NormalizeLanguage(tag) {
	case LangEN:
		return langIDEN
	case LangZH:
		return langIDZH
	case LangZHTW:
		return langIDZHTW
	default:
		return langIDVI
	}
}

func idToTag(id langID) string {
	switch id {
	case langIDEN:
		return LangEN
	case langIDZH:
		return LangZH
	case langIDZHTW:
		return LangZHTW
	default:
		return LangVI
	}
}

// Language returns the active canonical language code (vi-VN, en-US, zh-CN, or zh-Hant).
func Language() string {
	return idToTag(langID(currentLang.Load()))
}

// IsVietnamese reports whether the active UI language is Vietnamese.
func IsVietnamese() bool { return langID(currentLang.Load()) == langIDVI }

// IsEnglish reports whether the active UI language is English.
func IsEnglish() bool { return langID(currentLang.Load()) == langIDEN }

// IsChinese reports whether the active UI language is Simplified Chinese.
func IsChinese() bool { return langID(currentLang.Load()) == langIDZH }

// IsTraditional reports whether the active UI language is Traditional Chinese.
func IsTraditional() bool { return langID(currentLang.Load()) == langIDZHTW }

// IsLatinUI reports whether the active UI language uses a Latin script
// (Vietnamese or English), where labels are typically wider than CJK.
func IsLatinUI() bool {
	id := langID(currentLang.Load())
	return id == langIDVI || id == langIDEN
}

// SetLanguage atomically updates the active UI language and notifies any
// registered listeners. It is safe to call concurrently from any goroutine.
func SetLanguage(tag string) string {
	norm := NormalizeLanguage(tag)
	id := tagToID(norm)
	prev := langID(currentLang.Swap(int32(id)))
	if prev != id {
		listenerMu.RLock()
		cbs := slices.Clone(listeners)
		listenerMu.RUnlock()
		for _, cb := range cbs {
			cb(norm)
		}
	}
	return norm
}

// OnChange registers a callback invoked whenever SetLanguage changes the
// active language.
func OnChange(fn func(lang string)) {
	if fn == nil {
		return
	}
	listenerMu.Lock()
	listeners = append(listeners, fn)
	listenerMu.Unlock()
}

// NativeName returns the native display name for tag (e.g. "Tiếng Việt").
func NativeName(tag string) string {
	norm := NormalizeLanguage(tag)
	for _, opt := range SupportedLanguages {
		if opt.Code == norm {
			return opt.NativeName
		}
	}
	return "Tiếng Việt"
}

// T returns the localized string for semantic key in the active language,
// falling back through en-US -> zh-CN -> key if a translation is missing.
func T(key string) string {
	return TFor(Language(), key)
}

// Tf formats the localized template for semantic key using fmt.Sprintf.
func Tf(key string, args ...any) string {
	tmpl := T(key)
	if len(args) == 0 {
		return tmpl
	}
	return fmt.Sprintf(tmpl, args...)
}

// TFor returns the localized string for semantic key in the specified language.
func TFor(lang, key string) string {
	if key == "" {
		return ""
	}
	store := loadStore()
	norm := NormalizeLanguage(lang)
	switch norm {
	case LangVI:
		if v, ok := store.vi[key]; ok && v != "" {
			return v
		}
		if v, ok := store.en[key]; ok && v != "" {
			return v
		}
		if v, ok := store.zh[key]; ok && v != "" {
			return v
		}
	case LangEN:
		if v, ok := store.en[key]; ok && v != "" {
			return v
		}
		if v, ok := store.zh[key]; ok && v != "" {
			return v
		}
	case LangZH:
		if v, ok := store.zh[key]; ok && v != "" {
			return v
		}
		if v, ok := store.en[key]; ok && v != "" {
			return v
		}
	case LangZHTW:
		if v, ok := store.zh[key]; ok && v != "" {
			return hant.Convert(v)
		}
		if v, ok := store.en[key]; ok && v != "" {
			return v
		}
	}
	return key
}

// HasKey reports whether key exists in the specified locale catalog.
func HasKey(lang, key string) bool {
	store := loadStore()
	switch NormalizeLanguage(lang) {
	case LangVI:
		v, ok := store.vi[key]
		return ok && v != ""
	case LangEN:
		v, ok := store.en[key]
		return ok && v != ""
	case LangZH, LangZHTW:
		v, ok := store.zh[key]
		return ok && v != ""
	default:
		return false
	}
}

// Keys returns a sorted copy of all semantic keys present in the default catalog.
func Keys() []string {
	store := loadStore()
	keys := make([]string, 0, len(store.zh))
	for k := range store.zh {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Catalog returns a defensive copy of the key->value map for lang.
func Catalog(lang string) map[string]string {
	store := loadStore()
	var src map[string]string
	switch NormalizeLanguage(lang) {
	case LangVI:
		src = store.vi
	case LangEN:
		src = store.en
	case LangZH:
		src = store.zh
	case LangZHTW:
		out := make(map[string]string, len(store.zh))
		for k, v := range store.zh {
			out[k] = hant.Convert(v)
		}
		return out
	default:
		src = store.vi
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// LookupSourceKey returns the semantic key associated with a canonical Chinese
// UI string, if any.
func LookupSourceKey(zh string) (string, bool) {
	store := loadStore()
	k, ok := store.zhToKey[zh]
	return k, ok
}
