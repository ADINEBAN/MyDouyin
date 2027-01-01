package translate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMaskEntitiesPreservesUsernamesHashtagsURLsAndEmoji(t *testing.T) {
	t.Parallel()
	src := "太好看了 @xiao_ming #美食推荐# https://example.com/v/123 [捂脸] 🔥🇻🇳"
	m := MaskEntities(src)
	if strings.Contains(m.Masked, "@xiao_ming") ||
		strings.Contains(m.Masked, "#美食推荐#") ||
		strings.Contains(m.Masked, "https://example.com/v/123") ||
		strings.Contains(m.Masked, "[捂脸]") ||
		strings.Contains(m.Masked, "🔥") {
		t.Fatalf("entities not masked: %q", m.Masked)
	}
	if !m.HasTranslatableText() {
		t.Fatalf("expected translatable prose, got %q", m.PlainProse())
	}
	translated := strings.Replace(m.Masked, "太好看了", "Đẹp quá trời", 1)
	translated = strings.Replace(translated, "ZXTOK0XZ", "zx tok 0 xz", 1)
	restored := m.Restore(translated)
	want := "Đẹp quá trời @xiao_ming #美食推荐# https://example.com/v/123 [捂脸] 🔥🇻🇳"
	if restored != want {
		t.Fatalf("restored = %q, want %q", restored, want)
	}
}

func TestSkipVietnameseEmojiNumbersAndMetadataOnly(t *testing.T) {
	t.Parallel()
	for _, skip := range []string{
		"",
		"   ",
		"666",
		"123456",
		"100%!!!",
		"🔥🔥🔥👍😂",
		"[捂脸][赞]",
		"@alice #douyin https://x.co 🔥",
		"Video này đỉnh quá trời ơi, cảm ơn bạn!",
		"Quá đẹp luôn á",
	} {
		if NeedsTranslation(skip, "vi-VN") {
			t.Errorf("NeedsTranslation(%q, vi-VN) = true, want false", skip)
		}
	}
	for _, need := range []string{
		"笑死我了家人们",
		"这也太抽象了吧😂",
		"This video is awesome!",
	} {
		if !NeedsTranslation(need, "vi-VN") {
			t.Errorf("NeedsTranslation(%q, vi-VN) = false, want true", need)
		}
	}
}

func TestConfigNeverSerializesAPIKeyPlaintext(t *testing.T) {
	t.Parallel()
	cfg := Config{
		Enabled:  true,
		Provider: ProviderOpenAI,
		Model:    "gpt-5.4-nano",
		APIKey:   "sk-proj-supersecret1234567890",
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-proj") || strings.Contains(strings.ToLower(string(raw)), "apikey") {
		t.Fatalf("Config JSON leaked API key: %s", raw)
	}
	if got := RedactSecretError(errors.New("failed with sk-proj-abc1234567890xyz")); strings.Contains(got.Error(), "abc1234567890") {
		t.Fatalf("RedactSecretError did not scrub key: %v", got)
	}
}

func TestDisabledServiceNeverCallsNetwork(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := NewService(Config{
		Enabled:  false,
		Provider: ProviderOpenAI,
		Endpoint: srv.URL + "/v1/responses",
		APIKey:   "sk-test-1234567890",
	}, srv.Client())

	_, err := svc.Translate(context.Background(), "今天天气真好", "vi-VN")
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v, want ErrDisabled", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("disabled service made %d network requests", hits.Load())
	}
}

func TestOpenAIResponsesStructuredBatchIDAlignmentAndUsage(t *testing.T) {
	t.Parallel()
	var reqCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path = %q, want /v1/responses", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test-openai-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req responsesRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Model != "gpt-5.4-nano" {
			t.Errorf("model = %q, want gpt-5.4-nano", req.Model)
		}
		if req.Store {
			t.Error("store should be false for user privacy")
		}
		if req.Reasoning == nil || req.Reasoning.Effort != "none" {
			t.Errorf("gpt-5.4-nano should set reasoning.effort=none, got %+v", req.Reasoning)
		}
		if !strings.Contains(req.Instructions, "Chinese social media, Douyin, internet") {
			t.Errorf("instructions missing required prompt: %q", req.Instructions)
		}
		if req.Text.Format.Type != "json_schema" || !req.Text.Format.Strict {
			t.Errorf("expected strict json_schema format, got %+v", req.Text.Format)
		}

		var in struct {
			Items []BatchItem `json:"items"`
		}
		if err := json.Unmarshal([]byte(req.Input), &in); err != nil {
			t.Fatal(err)
		}
		// Return items in REVERSE order + an unknown rogue ID to prove strict ID matching!
		var outItems []map[string]string
		outItems = append(outItems, map[string]string{"id": "rogue-id", "translation": "should-ignore"})
		for i := len(in.Items) - 1; i >= 0; i-- {
			it := in.Items[i]
			outItems = append(outItems, map[string]string{
				"id":          it.ID,
				"translation": "VI:" + it.Text,
			})
		}
		encoded, _ := json.Marshal(map[string]any{"items": outItems})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"content": []map[string]any{
						{"type": "output_text", "text": string(encoded)},
					},
				},
			},
			"usage": map[string]any{
				"input_tokens":  120,
				"output_tokens": 80,
				"total_tokens":  200,
				"input_tokens_details": map[string]any{
					"cached_tokens": 20,
				},
			},
		})
	}))
	defer srv.Close()

	dir := t.TempDir()
	cacheFile := filepath.Join(dir, "cache.json")
	usageFile := filepath.Join(dir, "usage.json")

	cfg := Config{
		Enabled:         true,
		Provider:        ProviderOpenAI,
		Model:           "gpt-4.1-nano", // Deprecated legacy ID must auto-migrate to gpt-5.4-nano!
		Endpoint:        srv.URL + "/v1/responses",
		APIKey:          "sk-test-openai-key",
		DailyTokenLimit: 1000,
	}
	svc := NewServiceWithOptions(cfg, srv.Client(), Options{
		CachePath: cacheFile,
		UsagePath: usageFile,
	})

	// Send 25 comments (22 Chinese + 1 emoji-only + 1 Vietnamese + 1 duplicate):
	// Should batch into 2 requests (20 + 2) instead of 25!
	var batch []BatchItem
	for i := range 22 {
		batch = append(batch, BatchItem{ID: fmt.Sprintf("cm-%d", i), Text: fmt.Sprintf("评论内容第%d条 @user%d 🔥", i, i)})
	}
	batch = append(batch,
		BatchItem{ID: "cm-emoji", Text: "🔥🔥🔥 666"},
		BatchItem{ID: "cm-vi", Text: "Hay quá trời luôn!"},
		BatchItem{ID: "cm-dup", Text: "评论内容第0条 @user0 🔥"},
	)

	res, err := svc.TranslateBatch(context.Background(), batch, "vi-VN")
	if err != nil {
		t.Fatalf("TranslateBatch: %v", err)
	}
	if reqCount.Load() != 2 {
		t.Fatalf("expected 2 batched requests for 22 unique comments, got %d", reqCount.Load())
	}
	if _, leaked := res["rogue-id"]; leaked {
		t.Fatal("rogue-id leaked into result map")
	}
	if !res["cm-emoji"].Skipped || !res["cm-vi"].Skipped {
		t.Fatalf("emoji/vi items should be skipped: emoji=%+v vi=%+v", res["cm-emoji"], res["cm-vi"])
	}
	for i := range 22 {
		id := fmt.Sprintf("cm-%d", i)
		want := fmt.Sprintf("VI:评论内容第%d条 @user%d 🔥", i, i)
		if res[id].Text != want {
			t.Fatalf("id %s = %q, want %q (misaligned!)", id, res[id].Text, want)
		}
	}
	if res["cm-dup"].Text != res["cm-0"].Text {
		t.Fatalf("duplicate item did not receive same translation: %q vs %q", res["cm-dup"].Text, res["cm-0"].Text)
	}

	// Flush cache and restart service: cache hits must make 0 additional API calls!
	if err := svc.FlushCache(); err != nil {
		t.Fatal(err)
	}
	usage := svc.Usage()
	if usage.TodayTokens != 400 || usage.TodayRequests != 2 || usage.TodayCostUSD <= 0 {
		t.Fatalf("unexpected usage stats: %+v", usage)
	}

	restarted := NewServiceWithOptions(cfg, srv.Client(), Options{
		CachePath: cacheFile,
		UsagePath: usageFile,
	})
	if restarted.CacheCount() != 22 {
		t.Fatalf("persisted cache count = %d, want 22", restarted.CacheCount())
	}
	res2, err := restarted.TranslateBatch(context.Background(), []BatchItem{{ID: "x", Text: "评论内容第5条 @user5 🔥"}}, "vi-VN")
	if err != nil {
		t.Fatal(err)
	}
	if !res2["x"].FromCache || reqCount.Load() != 2 {
		t.Fatalf("expected disk cache hit with 0 new requests: res=%+v hits=%d", res2["x"], reqCount.Load())
	}

	// Clear cache works on memory + disk.
	cleared, err := restarted.ClearCache()
	if err != nil || cleared != 22 || restarted.CacheCount() != 0 {
		t.Fatalf("ClearCache = (%d, %v), remaining=%d", cleared, err, restarted.CacheCount())
	}
}

func TestDailyTokenLimitAndErrorClassification(t *testing.T) {
	t.Parallel()
	var mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 1:
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "bad key sk-secret1234567890"}})
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "insufficient_quota", "message": "exceeded quota"}})
		case 3:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "The model `old-model` has been deprecated"}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":      "completed",
				"output_text": `{"items":[{"id":"0","translation":"Xin chào"}]}`,
				"usage":       map[string]any{"input_tokens": 60, "output_tokens": 40, "total_tokens": 100},
			})
		}
	}))
	defer srv.Close()

	svc := NewService(Config{
		Enabled:         true,
		Provider:        ProviderOpenAI,
		Model:           "gpt-5.4-nano",
		Endpoint:        srv.URL + "/v1/responses",
		APIKey:          "sk-test-1234567890",
		DailyTokenLimit: 100,
	}, srv.Client())

	// 1st call consumes 100 tokens -> reaches daily cap.
	if _, err := svc.Translate(context.Background(), "你好", "vi-VN"); err != nil {
		t.Fatalf("1st translate failed: %v", err)
	}
	// 2nd distinct text must be blocked by daily token limit!
	if _, err := svc.Translate(context.Background(), "早上好", "vi-VN"); !errors.Is(err, ErrDailyLimitReached) {
		t.Fatalf("2nd translate err = %v, want ErrDailyLimitReached", err)
	}

	// Raise limit and test 401 + quota errors (and secret redaction).
	cfg := svc.Config()
	cfg.DailyTokenLimit = -1 // unlimited
	cfg.APIKey = "sk-test-1234567890"
	svc.SetConfig(cfg)

	mode.Store(1)
	_, err := svc.Translate(context.Background(), "晚上好", "vi-VN")
	if !errors.Is(err, ErrUnauthorized) || strings.Contains(err.Error(), "secret1234567890") {
		t.Fatalf("401 err = %v, want ErrUnauthorized with redacted key", err)
	}

	mode.Store(2)
	_, err = svc.Translate(context.Background(), "下午好", "vi-VN")
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("quota err = %v, want ErrQuotaExceeded", err)
	}

	mode.Store(3)
	_, err = svc.Translate(context.Background(), "晚安", "vi-VN")
	if !errors.Is(err, ErrModelDeprecated) {
		t.Fatalf("404 deprecated err = %v, want ErrModelDeprecated", err)
	}
}

func TestWindowsCredentialManagerRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows Credential Manager test runs on Windows")
	}
	// Use an isolated test target name so we never touch the user's real key.
	ks := windowsCredentialStore{target: "MyDouyin/OpenAI/TestKey_" + t.Name()}
	t.Cleanup(func() { _ = ks.Delete() })

	if err := ks.Save("sk-test-wincm-roundtrip-9876543210"); err != nil {
		t.Fatalf("Save to Windows Credential Manager failed: %v", err)
	}
	got, err := ks.Load()
	if err != nil {
		t.Fatalf("Load from Windows Credential Manager failed: %v", err)
	}
	if got != "sk-test-wincm-roundtrip-9876543210" {
		t.Fatalf("loaded = %q, want round-tripped secret", got)
	}
	if err := ks.Delete(); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	after, err := ks.Load()
	if err != nil || after != "" {
		t.Fatalf("after Delete: got %q, err=%v", after, err)
	}
}

func TestEnvVarFallback(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-env-test-key-000011112222")
	got, src := ResolveAPIKey(nil)
	if got != "sk-env-test-key-000011112222" || src != KeySourceEnv {
		t.Fatalf("ResolveAPIKey(nil) = (%q, %q), want env key", got, src)
	}
}
