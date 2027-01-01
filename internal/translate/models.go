package translate

import (
	"strings"
)

// ModelInfo describes an active OpenAI model available for translation along
// with its official published pricing (USD per 1M tokens) and recommended
// Responses API reasoning.effort value.
type ModelInfo struct {
	ID               string
	Label            string
	InputPerMillion  float64
	CachePerMillion  float64
	OutputPerMillion float64
	ReasoningEffort  string // "" omits reasoning; "none" disables thinking on GPT-5.4 family for lowest latency/cost
	Recommended      bool
}

// DefaultModel is OpenAI's active, lowest-cost, high-speed model on the
// Responses API with strong Chinese-to-Vietnamese social media translation
// quality and support for reasoning.effort="none".
const DefaultModel = "gpt-5.4-nano"

// SupportedModels lists currently active OpenAI Responses API models verified
// against official OpenAI pricing documentation (USD per 1M tokens).
var SupportedModels = []ModelInfo{
	{
		ID:               "gpt-5.4-nano",
		Label:            "gpt-5.4-nano ($0.20/$1.25 · Khuyên dùng)",
		InputPerMillion:  0.20,
		CachePerMillion:  0.02,
		OutputPerMillion: 1.25,
		ReasoningEffort:  "none",
		Recommended:      true,
	},
	{
		ID:               "gpt-5.4-mini",
		Label:            "gpt-5.4-mini ($0.75/$4.50 · Sắc thái cao)",
		InputPerMillion:  0.75,
		CachePerMillion:  0.075,
		OutputPerMillion: 4.50,
		ReasoningEffort:  "none",
	},
	{
		ID:               "gpt-5.4",
		Label:            "gpt-5.4 ($2.50/$15.00 · Chất lượng cao nhất)",
		InputPerMillion:  2.50,
		CachePerMillion:  0.25,
		OutputPerMillion: 15.00,
		ReasoningEffort:  "none",
	},
}

// MigrateDeprecatedModel transparently maps shut-down or deprecated OpenAI
// model IDs onto their active GPT-5.4 successors so existing settings.json
// files continue working without HTTP 404 errors.
func MigrateDeprecatedModel(modelID string) string {
	raw := strings.TrimSpace(modelID)
	low := strings.ToLower(raw)
	switch {
	case low == "" || low == "gpt-4.1-nano" || strings.HasPrefix(low, "gpt-4.1-nano-") ||
		low == "gpt-5-nano" || strings.HasPrefix(low, "gpt-5-nano-"):
		return "gpt-5.4-nano"
	case low == "gpt-4.1-mini" || strings.HasPrefix(low, "gpt-4.1-mini-") ||
		low == "gpt-5-mini" || strings.HasPrefix(low, "gpt-5-mini-") ||
		low == "gpt-4o-mini" || strings.HasPrefix(low, "gpt-4o-mini-"):
		return "gpt-5.4-mini"
	case low == "gpt-4.1" || strings.HasPrefix(low, "gpt-4.1-") ||
		low == "gpt-4o" || strings.HasPrefix(low, "gpt-4o-"):
		return "gpt-5.4"
	default:
		return raw
	}
}

// LookupModel returns pricing and parameter metadata for modelID. For custom
// or newer model IDs (e.g. gpt-6-* or custom proxy models), ReasoningEffort is
// left empty so the request never sends an unsupported reasoning parameter.
func LookupModel(modelID string) ModelInfo {
	id := strings.ToLower(strings.TrimSpace(modelID))
	for _, m := range SupportedModels {
		if strings.EqualFold(m.ID, id) {
			return m
		}
	}
	// Match dated snapshots like "gpt-5.4-nano-2026-03-17" (check longer IDs first).
	for _, m := range SupportedModels {
		if strings.HasPrefix(id, m.ID+"-") {
			cp := m
			cp.ID = strings.TrimSpace(modelID)
			return cp
		}
	}
	fallback := SupportedModels[0]
	fallback.ReasoningEffort = "" // Do not force reasoning.effort on unknown/custom models.
	if id != "" {
		fallback.ID = strings.TrimSpace(modelID)
	}
	return fallback
}

// EstimateCostUSD estimates the USD cost of a single request from token usage.
func EstimateCostUSD(modelID string, inputTokens, cachedInputTokens, outputTokens int64) float64 {
	m := LookupModel(modelID)
	if cachedInputTokens < 0 {
		cachedInputTokens = 0
	}
	if cachedInputTokens > inputTokens {
		cachedInputTokens = inputTokens
	}
	uncachedInput := inputTokens - cachedInputTokens
	return (float64(uncachedInput)*m.InputPerMillion +
		float64(cachedInputTokens)*m.CachePerMillion +
		float64(outputTokens)*m.OutputPerMillion) / 1_000_000.0
}
