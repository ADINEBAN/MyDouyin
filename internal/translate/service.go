// Package translate implements an independent AI content translation service
// powered primarily by the official OpenAI Responses API (POST /v1/responses)
// with Structured Outputs (JSON Schema), ID-keyed batching, OS credential
// storage (Windows Credential Manager / macOS Keychain), persistent local
// caching, daily token limit enforcement, and cost tracking.
//
// It is strictly opt-in (disabled by default), never hardcodes API keys, never
// persists plaintext API keys in settings.json, never sends Douyin cookies,
// sessions, login tokens, or private messages, and leaves the entire app fully
// functional offline when unconfigured.
package translate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ProviderKind identifies the configured translation backend.
type ProviderKind string

const (
	ProviderOpenAI         ProviderKind = "openai"
	ProviderOff            ProviderKind = "off"
	ProviderLibreTranslate ProviderKind = "libretranslate"
	ProviderGoogle         ProviderKind = "google"
	ProviderDeepL          ProviderKind = "deepl"
)

// DefaultDailyTokenLimit protects users from runaway API costs by default.
const DefaultDailyTokenLimit int64 = 200_000

// Batch sizing and concurrency limits.
const (
	BatchMinItems     = 10
	BatchMaxItems     = 20
	BatchMaxChars     = 2600
	DefaultMaxWorkers = 3
)

// Config holds user-configured AI translation preferences persisted in
// settings.json. Notice APIKey is tagged `json:"-"` so plaintext API keys can
// NEVER be serialized into settings.json or backups; keys live exclusively in
// the OS credential store (Windows Credential Manager / macOS Keychain) or the
// OPENAI_API_KEY environment variable.
type Config struct {
	Enabled         bool         `json:"enabled,omitempty"`
	ConsentAccepted bool         `json:"consentAccepted,omitempty"`
	Provider        ProviderKind `json:"provider,omitempty"`
	Model           string       `json:"model,omitempty"`
	Endpoint        string       `json:"endpoint,omitempty"`   // Optional custom Responses API proxy for shared-key backend deployments
	SourceLang      string       `json:"sourceLang,omitempty"` // "" = auto-detect
	TargetLang      string       `json:"targetLang,omitempty"` // "" or "vi-VN" = Vietnamese
	AutoComments    bool         `json:"autoComments,omitempty"`
	AutoReplies     bool         `json:"autoReplies,omitempty"`
	AutoDesc        bool         `json:"autoDesc,omitempty"`
	Bilingual       *bool        `json:"bilingual,omitempty"`       // nil or true = bilingual (original + translation below); false = translation only
	DailyTokenLimit int64        `json:"dailyTokenLimit,omitempty"` // 0 = DefaultDailyTokenLimit; -1 = unlimited

	// APIKey is held in memory only (for tests or runtime injection) and is
	// NEVER serialized to JSON.
	APIKey string `json:"-"`
}

// ShowBilingual reports whether translations display below the original text
// (default true) instead of replacing the displayed text.
func (c Config) ShowBilingual() bool {
	return c.Bilingual == nil || *c.Bilingual
}

// EffectiveDailyTokenLimit returns the active daily token cap (0 means unlimited).
func (c Config) EffectiveDailyTokenLimit() int64 {
	if c.DailyTokenLimit < 0 {
		return 0
	}
	if c.DailyTokenLimit == 0 {
		return DefaultDailyTokenLimit
	}
	return c.DailyTokenLimit
}

// EffectiveModel returns the configured active model ID (migrating retired
// legacy model IDs to their active GPT-5.4 replacements).
func (c Config) EffectiveModel() string {
	return MigrateDeprecatedModel(c.Model)
}

// EffectiveTargetLang returns the normalized target language (default "vi-VN").
func (c Config) EffectiveTargetLang() string {
	if t := strings.TrimSpace(c.TargetLang); t != "" {
		return t
	}
	return "vi-VN"
}

// Normalized returns a sanitized copy of c with defaults applied.
func (c Config) Normalized() Config {
	out := c
	out.Provider = NormalizeProvider(string(c.Provider))
	if out.Provider == "" {
		out.Provider = ProviderOpenAI
	}
	out.Model = MigrateDeprecatedModel(c.Model)
	out.Endpoint = strings.TrimRight(strings.TrimSpace(c.Endpoint), "/")
	out.SourceLang = strings.TrimSpace(c.SourceLang)
	out.TargetLang = strings.TrimSpace(c.TargetLang)
	if out.TargetLang == "" {
		out.TargetLang = "vi-VN"
	}
	out.APIKey = strings.TrimSpace(c.APIKey)
	return out
}

// Equal compares two Config values ignoring transient pointer identity.
func (c Config) Equal(other Config) bool {
	a, b := c.Normalized(), other.Normalized()
	return a.Enabled == b.Enabled &&
		a.ConsentAccepted == b.ConsentAccepted &&
		a.Provider == b.Provider &&
		a.Model == b.Model &&
		a.Endpoint == b.Endpoint &&
		a.SourceLang == b.SourceLang &&
		a.TargetLang == b.TargetLang &&
		a.AutoComments == b.AutoComments &&
		a.AutoReplies == b.AutoReplies &&
		a.AutoDesc == b.AutoDesc &&
		a.ShowBilingual() == b.ShowBilingual() &&
		a.DailyTokenLimit == b.DailyTokenLimit
}

// NormalizeProvider maps raw strings onto known ProviderKind values.
func NormalizeProvider(raw string) ProviderKind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "openai":
		return ProviderOpenAI
	case "off", "none":
		return ProviderOff
	case "libretranslate", "libre":
		return ProviderLibreTranslate
	case "google", "google_cloud", "google-cloud":
		return ProviderGoogle
	case "deepl":
		return ProviderDeepL
	default:
		return ProviderOpenAI
	}
}

// Validate checks whether c + apiKey satisfy the chosen provider's requirements.
func (c Config) ValidateWithKey(apiKey string) error {
	c = c.Normalized()
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		apiKey = c.APIKey
	}
	switch c.Provider {
	case ProviderOff:
		return ErrNotConfigured
	case ProviderOpenAI:
		// If targeting official OpenAI API (default endpoint), an API key is required.
		if c.Endpoint != "" && !strings.HasPrefix(c.Endpoint, "http://") && !strings.HasPrefix(c.Endpoint, "https://") {
			return fmt.Errorf("%w: must start with http:// or https://", ErrInvalidEndpoint)
		}
		if c.Endpoint == "" && apiKey == "" {
			return ErrMissingAPIKey
		}
		return nil
	case ProviderLibreTranslate:
		if c.Endpoint == "" {
			return ErrMissingEndpoint
		}
		if !strings.HasPrefix(c.Endpoint, "http://") && !strings.HasPrefix(c.Endpoint, "https://") {
			return fmt.Errorf("%w: must start with http:// or https://", ErrInvalidEndpoint)
		}
		return nil
	case ProviderGoogle, ProviderDeepL:
		if apiKey == "" {
			return ErrMissingAPIKey
		}
		return nil
	default:
		return fmt.Errorf("%w: %q", ErrUnsupportedProvider, c.Provider)
	}
}

// Validate validates c using its in-memory APIKey (or returns ErrMissingAPIKey
// if no key is loaded).
func (c Config) Validate() error { return c.ValidateWithKey(c.APIKey) }

// Sentinel errors returned by Service.
var (
	ErrDisabled            = errors.New("AI translation is disabled")
	ErrNotConfigured       = errors.New("translation provider is not configured")
	ErrMissingEndpoint     = errors.New("translation endpoint URL is required")
	ErrInvalidEndpoint     = errors.New("invalid translation endpoint URL")
	ErrMissingAPIKey       = errors.New("OpenAI API key is required")
	ErrUnsupportedProvider = errors.New("unsupported translation provider")
	ErrUnsupportedLanguage = errors.New("target language is not supported by provider")
	ErrUnauthorized        = errors.New("OpenAI API key rejected (401)")
	ErrModelDeprecated     = errors.New("OpenAI model is deprecated or unavailable")
	ErrRateLimited         = errors.New("OpenAI rate limit exceeded (429)")
	ErrQuotaExceeded       = errors.New("OpenAI account quota exceeded")
	ErrDailyLimitReached   = errors.New("daily token limit reached")
	ErrTimeout             = errors.New("translation request timed out")
	ErrNetwork             = errors.New("translation network error")
	ErrModelRefusal        = errors.New("model refused translation request")
)

// Provider is the pluggable backend interface for translating plain text.
type Provider interface {
	Name() ProviderKind
	SupportsTarget(targetLang string) bool
	Translate(ctx context.Context, text, targetLang string) (string, error)
}

// Result describes the outcome of translating one item.
type Result struct {
	Text      string // Translated text (or original when Skipped == true)
	FromCache bool   // True when served from local memory/disk cache
	Skipped   bool   // True when text was empty, emoji/numbers-only, or already in targetLang
}

// Options configures persistent storage paths and keystore injection for Service.
type Options struct {
	CachePath     string
	UsagePath     string
	KeyStore      KeyStore
	MaxConcurrent int
}

// Service orchestrates AI translation with batching, ID-strict Structured
// Outputs, concurrency limiting, persistent LRU caching, daily token cap
// enforcement, cost tracking, and secure OS key retrieval.
type Service struct {
	mu       sync.Mutex
	cfg      Config
	client   *http.Client
	override Provider
	keyStore KeyStore
	cache    *persistentCache
	usage    *usageTracker
	sem      chan struct{}
}

// NewService constructs a Service with default in-memory cache/usage.
func NewService(cfg Config, client *http.Client) *Service {
	return NewServiceWithOptions(cfg, client, Options{})
}

// NewServiceWithOptions constructs a Service wired to persistent disk cache,
// daily usage storage, and an OS KeyStore.
func NewServiceWithOptions(cfg Config, client *http.Client, opts Options) *Service {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	maxConc := opts.MaxConcurrent
	if maxConc <= 0 {
		maxConc = DefaultMaxWorkers
	}
	return &Service{
		cfg:      cfg.Normalized(),
		client:   client,
		keyStore: opts.KeyStore,
		cache:    newPersistentCache(opts.CachePath, defaultCacheCap),
		usage:    newUsageTracker(opts.UsagePath),
		sem:      make(chan struct{}, maxConc),
	}
}

// SetConfig updates the active configuration safely at runtime.
func (s *Service) SetConfig(cfg Config) {
	s.mu.Lock()
	s.cfg = cfg.Normalized()
	s.mu.Unlock()
}

// Config returns a copy of the active Config (without exposing secrets).
func (s *Service) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// SetProvider injects a custom Provider implementation (primarily for tests).
func (s *Service) SetProvider(p Provider) {
	s.mu.Lock()
	s.override = p
	s.mu.Unlock()
}

// KeyStatus returns whether an API key is available and where it came from.
func (s *Service) KeyStatus() (configured bool, source KeySource) {
	key, src := s.resolveKey()
	return key != "", src
}

func (s *Service) resolveKey() (string, KeySource) {
	s.mu.Lock()
	memKey := strings.TrimSpace(s.cfg.APIKey)
	ks := s.keyStore
	s.mu.Unlock()
	if memKey != "" {
		return memKey, KeySourceKeyStore
	}
	return ResolveAPIKey(ks)
}

// Usage returns the current daily and cumulative token/cost statistics.
func (s *Service) Usage() UsageSnapshot {
	return s.usage.snapshot()
}

// ResetUsage clears recorded token/cost statistics.
func (s *Service) ResetUsage() {
	s.usage.reset()
}

// CacheCount returns the number of cached translation entries.
func (s *Service) CacheCount() int {
	return s.cache.size()
}

// ClearCache wipes both in-memory and on-disk translation caches.
func (s *Service) ClearCache() (int, error) {
	return s.cache.Clear()
}

// FlushCache persists any dirty cache entries to disk immediately.
func (s *Service) FlushCache() error {
	return s.cache.Flush()
}

// NeedsTranslation reports whether text contains translatable prose (ignoring
// emoji, numbers, @usernames, #hashtags, and URLs) not already in targetLang.
func NeedsTranslation(text, targetLang string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	masked := MaskEntities(trimmed)
	if !masked.HasTranslatableText() {
		return false
	}
	return !AlreadyInLanguage(masked.PlainProse(), targetLang)
}

// LookupCache returns a cached translation without invoking any network API.
func (s *Service) LookupCache(text, targetLang string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", false
	}
	target := NormalizeTargetLang(targetLang)
	if target == "" {
		return "", false
	}
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	ck := cacheKey{
		Provider: cfg.Provider,
		Model:    cfg.EffectiveModel(),
		Target:   target,
		Text:     trimmed,
	}
	return s.cache.get(ck)
}

// Translate translates a single piece of text into targetLang while preserving
// @usernames, #hashtags, URLs, and emoji.
func (s *Service) Translate(ctx context.Context, text, targetLang string) (Result, error) {
	resMap, err := s.TranslateBatch(ctx, []BatchItem{{ID: "0", Text: text}}, targetLang)
	if res, ok := resMap["0"]; ok {
		return res, err
	}
	return Result{}, err
}

// TranslateBatch translates a slice of ID-keyed items efficiently:
//   - Skips empty, emoji/number-only, and same-language items without calling OpenAI.
//   - Serves cached items immediately from the persistent LRU cache.
//   - Deduplicates identical uncached texts across items.
//   - Groups 10–20 uncached unique items (bounded by BatchMaxChars) per
//     OpenAI Responses API request using Structured Outputs (JSON Schema).
//   - Enforces the user's daily token limit and limits concurrent requests.
//   - Matches every translation strictly by item ID so results are never mixed up.
func (s *Service) TranslateBatch(ctx context.Context, items []BatchItem, targetLang string) (map[string]Result, error) {
	out := make(map[string]Result, len(items))
	if len(items) == 0 {
		return out, nil
	}
	target := NormalizeTargetLang(targetLang)
	if target == "" {
		return out, fmt.Errorf("%w: %q", ErrUnsupportedLanguage, targetLang)
	}

	s.mu.Lock()
	cfg := s.cfg
	override := s.override
	client := s.client
	s.mu.Unlock()

	model := cfg.EffectiveModel()
	type pendingItem struct {
		ids    []string
		orig   string
		masked MaskedText
		ck     cacheKey
	}
	var pending []pendingItem
	byOrig := make(map[string]int)

	for _, it := range items {
		trimmed := strings.TrimSpace(it.Text)
		if trimmed == "" {
			out[it.ID] = Result{Text: it.Text, Skipped: true}
			continue
		}
		masked := MaskEntities(trimmed)
		if !masked.HasTranslatableText() || AlreadyInLanguage(masked.PlainProse(), target) {
			out[it.ID] = Result{Text: trimmed, Skipped: true}
			continue
		}
		ck := cacheKey{
			Provider: cfg.Provider,
			Model:    model,
			Target:   target,
			Text:     trimmed,
		}
		if override != nil {
			ck.Provider = override.Name()
		}
		if cached, ok := s.cache.get(ck); ok {
			out[it.ID] = Result{Text: cached, FromCache: true}
			continue
		}
		if idx, dup := byOrig[trimmed]; dup {
			pending[idx].ids = append(pending[idx].ids, it.ID)
		} else {
			byOrig[trimmed] = len(pending)
			pending = append(pending, pendingItem{
				ids:    []string{it.ID},
				orig:   trimmed,
				masked: masked,
				ck:     ck,
			})
		}
	}
	if len(pending) == 0 {
		return out, nil
	}

	// Verify enabled, credentials, and daily token quota before touching the network.
	var (
		prov Provider
		err  error
	)
	if override != nil {
		prov = override
	} else {
		if !cfg.Enabled {
			return out, ErrDisabled
		}
		apiKey, _ := s.resolveKey()
		if err = cfg.ValidateWithKey(apiKey); err != nil {
			return out, err
		}
		if err = s.usage.checkLimit(cfg.EffectiveDailyTokenLimit()); err != nil {
			return out, err
		}
		prov, err = buildProvider(cfg, apiKey, client)
		if err != nil {
			return out, err
		}
	}
	if !prov.SupportsTarget(target) {
		return out, fmt.Errorf("%w: %s (%s)", ErrUnsupportedLanguage, target, prov.Name())
	}

	// Partition pending items into adaptive chunks of up to BatchMaxItems (20)
	// and BatchMaxChars (~2600 chars) so each API call stays fast and cheap.
	var chunks [][]pendingItem
	for start := 0; start < len(pending); {
		end, chars := start, 0
		for end < len(pending) && end-start < BatchMaxItems && (end == start || chars+len(pending[end].masked.Masked) <= BatchMaxChars) {
			chars += len(pending[end].masked.Masked)
			end++
		}
		chunks = append(chunks, pending[start:end])
		start = end
	}

	var (
		resMu    sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	recordErr := func(e error) {
		if e == nil {
			return
		}
		resMu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		resMu.Unlock()
	}

	for _, chunk := range chunks {
		if ctx.Err() != nil {
			recordErr(classifyTransportErr(ctx.Err()))
			break
		}
		// Acquire concurrency semaphore while honoring context cancellation.
		select {
		case s.sem <- struct{}{}:
		case <-ctx.Done():
			recordErr(classifyTransportErr(ctx.Err()))
			continue
		}

		wg.Add(1)
		go func(chunk []pendingItem) {
			defer wg.Done()
			defer func() { <-s.sem }()

			if override == nil {
				if err := s.usage.checkLimit(cfg.EffectiveDailyTokenLimit()); err != nil {
					recordErr(err)
					return
				}
			}

			if bp, ok := prov.(BatchProvider); ok {
				reqItems := make([]BatchItem, len(chunk))
				for i, p := range chunk {
					reqItems[i] = BatchItem{ID: p.ids[0], Text: p.masked.Masked}
				}
				translatedMap, usage, err := bp.TranslateBatch(ctx, reqItems, target)
				s.usage.record(model, usage)
				if err != nil {
					recordErr(err)
					return
				}
				resMu.Lock()
				for _, p := range chunk {
					rawTr := translatedMap[p.ids[0]]
					restored := strings.TrimSpace(p.masked.Restore(rawTr))
					if restored == "" {
						continue
					}
					s.cache.put(p.ck, restored)
					for _, id := range p.ids {
						out[id] = Result{Text: restored}
					}
				}
				resMu.Unlock()
				return
			}

			// Fallback for non-batch providers.
			for _, p := range chunk {
				if ctx.Err() != nil {
					recordErr(classifyTransportErr(ctx.Err()))
					return
				}
				rawTr, err := prov.Translate(ctx, p.masked.Masked, target)
				if err != nil {
					recordErr(err)
					continue
				}
				restored := strings.TrimSpace(p.masked.Restore(rawTr))
				if restored == "" {
					continue
				}
				s.cache.put(p.ck, restored)
				resMu.Lock()
				for _, id := range p.ids {
					out[id] = Result{Text: restored}
				}
				resMu.Unlock()
			}
		}(chunk)
	}
	wg.Wait()

	return out, firstErr
}

// TestConnection verifies the configured OpenAI API key and model against
// POST /v1/responses using a tiny synthetic phrase (never user content).
func (s *Service) TestConnection(ctx context.Context, targetLang string) (string, UsageDelta, error) {
	s.mu.Lock()
	cfg := s.cfg
	client := s.client
	override := s.override
	s.mu.Unlock()

	target := NormalizeTargetLang(targetLang)
	if target == "" {
		target = "vi"
	}
	sample := "太厉害了"
	if target == "zh" || target == "zh-hant" {
		sample = "Awesome"
	}

	var (
		prov Provider
		err  error
	)
	if override != nil {
		prov = override
	} else {
		apiKey, _ := s.resolveKey()
		if err = cfg.ValidateWithKey(apiKey); err != nil {
			return "", UsageDelta{}, err
		}
		prov, err = buildProvider(cfg, apiKey, client)
		if err != nil {
			return "", UsageDelta{}, err
		}
	}
	if !prov.SupportsTarget(target) {
		return "", UsageDelta{}, fmt.Errorf("%w: %s (%s)", ErrUnsupportedLanguage, target, prov.Name())
	}
	if bp, ok := prov.(BatchProvider); ok {
		out, usage, err := bp.TranslateBatch(ctx, []BatchItem{{ID: "test", Text: sample}}, target)
		s.usage.record(cfg.EffectiveModel(), usage)
		if err != nil {
			return "", usage, err
		}
		return strings.TrimSpace(out["test"]), usage, nil
	}
	text, err := prov.Translate(ctx, sample, target)
	return strings.TrimSpace(text), UsageDelta{}, err
}
