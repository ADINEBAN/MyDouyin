package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func buildProvider(cfg Config, apiKey string, client *http.Client) (Provider, error) {
	switch cfg.Provider {
	case ProviderOpenAI:
		return newOpenAIResponsesProvider(cfg, apiKey, client), nil
	case ProviderLibreTranslate:
		return &libreTranslateProvider{
			endpoint: cfg.Endpoint,
			apiKey:   apiKey,
			client:   client,
		}, nil
	case ProviderGoogle:
		ep := cfg.Endpoint
		if ep == "" {
			ep = "https://translation.googleapis.com/language/translate/v2"
		}
		return &googleCloudProvider{
			endpoint: ep,
			apiKey:   apiKey,
			client:   client,
		}, nil
	case ProviderDeepL:
		ep := cfg.Endpoint
		if ep == "" {
			if strings.HasSuffix(apiKey, ":fx") {
				ep = "https://api-free.deepl.com/v2/translate"
			} else {
				ep = "https://api.deepl.com/v2/translate"
			}
		}
		return &deepLProvider{
			endpoint: ep,
			apiKey:   apiKey,
			client:   client,
		}, nil
	default:
		return nil, ErrNotConfigured
	}
}

// ---------- LibreTranslate (self-hosted) ----------

type libreTranslateProvider struct {
	endpoint string
	apiKey   string
	client   *http.Client
}

func (p *libreTranslateProvider) Name() ProviderKind { return ProviderLibreTranslate }

func (p *libreTranslateProvider) SupportsTarget(targetLang string) bool {
	return NormalizeTargetLang(targetLang) != ""
}

func (p *libreTranslateProvider) Translate(ctx context.Context, text, targetLang string) (string, error) {
	target := NormalizeTargetLang(targetLang)
	if target == "zh-hant" {
		target = "zt" // LibreTranslate Traditional Chinese code
	}
	payload := map[string]string{
		"q":      text,
		"source": "auto",
		"target": target,
		"format": "text",
	}
	if p.apiKey != "" {
		payload["api_key"] = p.apiKey
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	endpoint := p.endpoint
	if !strings.HasSuffix(endpoint, "/translate") {
		endpoint += "/translate"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error != "" {
			return "", fmt.Errorf("LibreTranslate (%d): %s", resp.StatusCode, apiErr.Error)
		}
		return "", fmt.Errorf("LibreTranslate HTTP %d", resp.StatusCode)
	}
	var out struct {
		TranslatedText string `json:"translatedText"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("LibreTranslate decode: %w", err)
	}
	return out.TranslatedText, nil
}

// ---------- Google Cloud Translation API v2 (official) ----------

type googleCloudProvider struct {
	endpoint string
	apiKey   string
	client   *http.Client
}

func (p *googleCloudProvider) Name() ProviderKind { return ProviderGoogle }

func (p *googleCloudProvider) SupportsTarget(targetLang string) bool {
	return NormalizeTargetLang(targetLang) != ""
}

func (p *googleCloudProvider) Translate(ctx context.Context, text, targetLang string) (string, error) {
	target := NormalizeTargetLang(targetLang)
	switch target {
	case "zh":
		target = "zh-CN"
	case "zh-hant":
		target = "zh-TW"
	}
	u, err := url.Parse(p.endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("key", p.apiKey)
	u.RawQuery = q.Encode()

	body, err := json.Marshal(struct {
		Q      []string `json:"q"`
		Target string   `json:"target"`
		Format string   `json:"format"`
	}{
		Q:      []string{text},
		Target: target,
		Format: "text",
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error.Message != "" {
			return "", fmt.Errorf("Google Cloud Translation (%d): %s", resp.StatusCode, apiErr.Error.Message)
		}
		return "", fmt.Errorf("Google Cloud Translation HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			Translations []struct {
				TranslatedText string `json:"translatedText"`
			} `json:"translations"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("Google Cloud Translation decode: %w", err)
	}
	if len(out.Data.Translations) == 0 {
		return "", nil
	}
	return out.Data.Translations[0].TranslatedText, nil
}

// ---------- DeepL API (official) ----------

type deepLProvider struct {
	endpoint string
	apiKey   string
	client   *http.Client
}

func (p *deepLProvider) Name() ProviderKind { return ProviderDeepL }

func deepLTargetCode(targetLang string) (string, bool) {
	switch NormalizeTargetLang(targetLang) {
	case "vi":
		return "VI", true
	case "en":
		return "EN-US", true
	case "zh":
		return "ZH-HANS", true
	case "zh-hant":
		return "ZH-HANT", true
	default:
		return "", false
	}
}

func (p *deepLProvider) SupportsTarget(targetLang string) bool {
	_, ok := deepLTargetCode(targetLang)
	return ok
}

func (p *deepLProvider) Translate(ctx context.Context, text, targetLang string) (string, error) {
	code, ok := deepLTargetCode(targetLang)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnsupportedLanguage, targetLang)
	}
	body, err := json.Marshal(struct {
		Text       []string `json:"text"`
		TargetLang string   `json:"target_lang"`
	}{
		Text:       []string{text},
		TargetLang: code,
	})
	if err != nil {
		return "", err
	}
	endpoint := p.endpoint
	if !strings.HasSuffix(endpoint, "/translate") {
		endpoint += "/v2/translate"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "DeepL-Auth-Key "+p.apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Message != "" {
			return "", fmt.Errorf("DeepL (%d): %s", resp.StatusCode, apiErr.Message)
		}
		return "", fmt.Errorf("DeepL HTTP %d", resp.StatusCode)
	}
	var out struct {
		Translations []struct {
			Text string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("DeepL decode: %w", err)
	}
	if len(out.Translations) == 0 {
		return "", nil
	}
	return out.Translations[0].Text, nil
}
