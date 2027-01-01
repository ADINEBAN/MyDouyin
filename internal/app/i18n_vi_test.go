package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"douyin/internal/dy"
	"douyin/internal/tiktok"
	"douyin/internal/translate"

	"github.com/egoist/mygo/ui"
)

func TestVietnameseDefaultAndSettingsSweep(t *testing.T) {
	defer setUILang("")
	file := filepath.Join(t.TempDir(), "settings.json")
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(file)

	if uiLang() != langVietnamese {
		t.Fatalf("fresh install uiLang = %q, want %q", uiLang(), langVietnamese)
	}
	if runtime.GOOS == "windows" && !strings.HasPrefix(a.effectiveUIFont(), "Segoe UI") {
		t.Fatalf("Vietnamese default Windows font = %q, want Segoe UI prefix", a.effectiveUIFont())
	}

	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatalf("open Settings in Vietnamese: %v; texts=%q", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("Cài đặt") || !tt.HasText("Giao diện & Cửa sổ") {
		t.Fatalf("Settings did not render in Vietnamese: %q", tt.Texts())
	}

	keep := []string{"简体中文", "繁體中文", "@作者", "作"}
	for _, name := range settingsPageNames {
		if err := tt.Click(tl(name)); err != nil {
			t.Fatalf("settings page %s (%s): %v; texts=%q", name, tl(name), err, tt.Texts())
		}
		tt.Frame()
		body, _ := tt.Find(tl(name))
		var left []string
		for range 8 {
			for _, s := range han(tt.Texts(), keep...) {
				if !contains(left, s) && !isAllowedVIHan(s) {
					left = append(left, s)
				}
			}
			tt.Scroll(body.X+300, body.Y+200, 0, 300)
			tt.Frame()
		}
		if len(left) > 0 {
			t.Errorf("Vietnamese settings → %s still shows Chinese: %q", tl(name), left)
		}
		if name == "各模式专属" {
			for i := range modeGroupCount {
				lbl := tl(settingsModeGroupLabels[i])
				if err := tt.Click(lbl); err != nil {
					t.Fatalf("mode group %s: %v", lbl, err)
				}
				tt.Frame()
				for _, s := range han(tt.Texts(), keep...) {
					if !isAllowedVIHan(s) {
						t.Errorf("Vietnamese settings → %s → %s still shows Chinese: %q", tl(name), lbl, s)
					}
				}
			}
		}
	}
}

func TestVietnameseModesZeroChineseLeak(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")
	fixtures := []string{"@作者", "作", "作者"}
	look := func(t *testing.T, a *app, tt *ui.Tester, frames int) {
		t.Helper()
		var left []string
		for range frames {
			select {
			case fn := <-a.posted:
				fn()
			case <-time.After(10 * time.Millisecond):
			}
			tt.Frame()
			for _, s := range han(tt.Texts(), fixtures...) {
				if !contains(left, s) && !isAllowedVIHan(s) {
					left = append(left, s)
				}
			}
		}
		if len(left) > 0 {
			t.Errorf("%s in Vietnamese shows leftover Chinese: %q", a.mode, left)
		}
	}
	t.Run("douyin", func(t *testing.T) {
		a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 64)})
		tt := newTester(a)
		look(t, a, tt, 3)
		if err := tt.Click(tl("切换模式")); err != nil {
			t.Fatalf("%v; %q", err, tt.Texts())
		}
		look(t, a, tt, 2)
	})
	t.Run("bili", func(t *testing.T) {
		a, tt, _ := newBiliTestApp(t, &stubBiliService{})
		a.switchMode(modeBili)
		look(t, a, tt, 20)
	})
	t.Run("hongguo", func(t *testing.T) {
		a, tt := newHGTestApp(t, &stubHGService{})
		a.switchMode(modeHongguo)
		look(t, a, tt, 20)
	})
	t.Run("mytv", func(t *testing.T) {
		a, tt, _ := newTVTestApp(t, newFakeTVService())
		a.switchMode(modeTVBox)
		look(t, a, tt, 20)
	})
	t.Run("renren", func(t *testing.T) {
		a, tt, _ := newRRTestApp(t, &stubRRService{}, nil)
		a.switchMode(modeRenren)
		look(t, a, tt, 20)
	})
	t.Run("fanqie", func(t *testing.T) {
		a, tt := newFQTestApp(t, nil)
		a.switchMode(modeFanqie)
		look(t, a, tt, 5)
		a.fqSelectRoot(fqRootRecent)
		look(t, a, tt, 3)
	})
	t.Run("mylive", func(t *testing.T) {
		a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 64)})
		tt := newTester(a)
		a.switchMode(modeLive)
		look(t, a, tt, 4)
	})
	t.Run("myximalaya", func(t *testing.T) {
		a, tt, _, _ := newXMTestApp(t, &fakeXMService{})
		a.switchMode(modeXimalaya)
		look(t, a, tt, 4)
	})
	t.Run("mydongpian", func(t *testing.T) {
		a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 64)})
		dm, _ := a.ensurePluginRegistry().Manifest("dongpian")
		registerEmptyPlugin(a, dm)
		tt := newTester(a)
		a.switchMode(pluginMode("dongpian"))
		look(t, a, tt, 4)
	})
}

func TestLanguageSwitchingPreservesSessionPlaybackAndPersists(t *testing.T) {
	defer setUILang("")
	file := filepath.Join(t.TempDir(), "settings.json")
	feed := stub("推荐", 3)
	feed.idx = 1
	a := withRoots(&app{
		pages: []*page{feed},
		me:    dy.User{ID: "u-self-1", Name: "Người dùng VN"},
	})
	a.loadSettings(file)
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click(tl("设置")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Rapidly switch across Vietnamese -> English -> Simplified Chinese -> Vietnamese.
	for _, target := range []struct {
		name string
		code string
	}{
		{"English", langEnglish},
		{"简体中文", langChinese},
		{"Tiếng Việt", langVietnamese},
	} {
		chooseLang(t, tt, target.name)
		if uiLang() != target.code {
			t.Fatalf("after picking %s, uiLang = %q, want %q", target.name, uiLang(), target.code)
		}
		if a.me.ID != "u-self-1" {
			t.Fatalf("switching language cleared signed-in user: %+v", a.me)
		}
		if a.cur().idx != 1 {
			t.Fatalf("switching language reset current video index: got %d, want 1", a.cur().idx)
		}
	}

	flushTestSettings(t, a)
	raw, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(raw), `"lang": "vi-VN"`) {
		t.Fatalf("vi-VN not persisted: %s %v", raw, err)
	}

	// Simulate restart and verify Vietnamese restores automatically.
	setUILang(langEnglish)
	restarted := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	restarted.loadSettings(file)
	if uiLang() != langVietnamese {
		t.Fatalf("restart did not restore vi-VN: got %q", uiLang())
	}

	// Also verify legacy "en" settings file migrates seamlessly to en-US.
	legacyFile := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacyFile, []byte(`{"lang": "en"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyApp := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	legacyApp.loadSettings(legacyFile)
	if uiLang() != langEnglish {
		t.Fatalf("legacy lang=en did not load English: got %q", uiLang())
	}
}

func TestVietnameseFormattingInApp(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")

	if got := count(10_000); got != "10 N" {
		t.Errorf("count(10000) = %q, want 10 N", got)
	}
	if got := count(100_000); got != "100 N" {
		t.Errorf("count(100000) = %q, want 100 N", got)
	}
	if got := count(1_000_000); got != "1 Tr" {
		t.Errorf("count(1000000) = %q, want 1 Tr", got)
	}
	if got := biliCount(100_000_000); got != "100 Tr" {
		t.Errorf("biliCount(100M) = %q, want 100 Tr", got)
	}
	if got := fqWordCountLabel(120_000); got != "120 N chữ" {
		t.Errorf("fqWordCountLabel(120000) = %q, want 120 N chữ", got)
	}

	now := time.Date(2027, 1, 15, 14, 30, 0, 0, time.Local)
	if got := ago(now.Add(-20*time.Second), now); got != "Vừa xong" {
		t.Errorf("ago(20s) = %q", got)
	}
	if got := ago(now.Add(-5*time.Minute), now); got != "5 phút trước" {
		t.Errorf("ago(5m) = %q", got)
	}
	if got := ago(now.Add(-2*time.Hour), now); got != "2 giờ trước" {
		t.Errorf("ago(2h) = %q", got)
	}
	if got := ago(now.Add(-30*time.Hour), now); got != "Hôm qua" {
		t.Errorf("ago(30h) = %q", got)
	}
	if got := stageClockFormat(now, true, false, false); got != "15/01/2027 14:30" {
		t.Errorf("stageClockFormat(vi) = %q, want 15/01/2027 14:30", got)
	}
}

func TestVietnameseLayoutResolutionsAndThemes(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")

	resolutions := [][2]float32{
		{1366, 768},
		{1920, 1080},
		{2560, 1600},
	}
	scales := []float32{1.0, 1.25, 1.5, 1.75, 2.0}
	themes := []string{"dark", "light"}

	for _, theme := range themes {
		for _, res := range resolutions {
			for _, sc := range scales {
				a := withRoots(&app{
					pages:           []*page{stub("推荐", 1)},
					dockLabels:      true,
					settingsOpen:    true,
					settingsWasOpen: true,
					settingsPage:    settingsLook,
					uiScale:         sc,
				})
				a.orbit.theme = theme
				tt := ui.NewTester(a.view, int(res[0]/sc), int(res[1]/sc))
				tt.Frame()
				if !tt.HasText("Cài đặt") || !tt.HasText("Ngôn ngữ ứng dụng") {
					t.Fatalf("layout render failed at theme=%s %vx%v scale=%.2f", theme, res[0], res[1], sc)
				}
			}
		}
	}
}

func TestContentTranslationEndToEndDouyin(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		out := strings.ReplaceAll(req["q"], "今天天气真好", "Thời tiết hôm nay thật đẹp")
		out = strings.ReplaceAll(out, "太精彩了", "Quá tuyệt vời")
		out = strings.ReplaceAll(out, "感谢分享", "Cảm ơn đã chia sẻ")
		out = strings.ReplaceAll(out, "记录日常生活", "Ghi lại cuộc sống hàng ngày")
		_ = json.NewEncoder(w).Encode(map[string]string{"translatedText": out})
	}))
	defer srv.Close()

	a := withRoots(&app{
		pages:  []*page{stub("推荐", 1)},
		posted: make(chan func(), 32),
	})
	a.contentTrans.cfg = translate.Config{
		Enabled:  true,
		Provider: translate.ProviderLibreTranslate,
		Endpoint: srv.URL,
	}
	a.contentTrans.svc = translate.NewService(a.contentTrans.cfg, srv.Client())

	waitUntil := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for async translation post")
			}
			select {
			case fn := <-a.posted:
				fn()
			case <-time.After(10 * time.Millisecond):
			}
		}
	}

	// 1. Video description translation preserves original s.v.Desc and hashtags/mentions.
	s := a.cur().list[0]
	s.v.Desc = "今天天气真好 @xiaoming #vlog"
	if !a.captionCanTranslate(s) {
		t.Fatal("expected Douyin description to be translatable when ContentTranslate is enabled")
	}
	a.toggleDescTranslation(s)
	waitUntil(func() bool { return !s.descTranslating })
	if s.v.Desc != "今天天气真好 @xiaoming #vlog" {
		t.Fatalf("original description mutated: %q", s.v.Desc)
	}
	if !s.descShowTrans || s.descTrans != "Thời tiết hôm nay thật đẹp @xiaoming #vlog" {
		t.Fatalf("desc translation = %q (show=%v)", s.descTrans, s.descShowTrans)
	}
	// Toggle back to original.
	a.toggleDescTranslation(s)
	if s.descShowTrans {
		t.Fatal("second click should hide translation and show original")
	}

	// 2. Comment and comment reply translation preserve original cm.Text.
	sh := &sheet{v: s.v}
	cm := dy.Comment{ID: "c1", Author: "A", Text: "太精彩了 🔥"}
	reply := dy.Comment{ID: "r1", Author: "B", Text: "感谢分享 @A"}
	a.toggleCommentTranslation(sh, cm)
	a.toggleCommentTranslation(sh, reply)
	waitUntil(func() bool { return !sh.trans["c1"].busy && !sh.trans["r1"].busy })
	if cm.Text != "太精彩了 🔥" || reply.Text != "感谢分享 @A" {
		t.Fatal("original comment or reply mutated")
	}
	if got := sh.trans["c1"].text; got != "Quá tuyệt vời 🔥" {
		t.Fatalf("comment translation = %q", got)
	}
	if got := sh.trans["r1"].text; got != "Cảm ơn đã chia sẻ @A" {
		t.Fatalf("reply translation = %q", got)
	}

	// 3. User bio translation preserves original signature.
	u := dy.User{ID: "u99", Name: "Creator", Signature: "记录日常生活 #life"}
	if !a.bioCanTranslate(u.Signature) {
		t.Fatal("expected Chinese user bio to be translatable in Vietnamese mode")
	}
	bioKey := u.ID + "\x00" + u.Signature
	a.toggleBioTranslation(bioKey, u.Signature)
	waitUntil(func() bool { return a.contentTrans.bio[bioKey] != nil && !a.contentTrans.bio[bioKey].busy })
	if u.Signature != "记录日常生活 #life" {
		t.Fatal("original bio mutated")
	}
	if tr := a.contentTrans.bio[bioKey]; tr == nil || !tr.show || tr.text != "Ghi lại cuộc sống hàng ngày #life" {
		t.Fatalf("bio translation = %+v", tr)
	}
}

type testMemKeyStore struct {
	mu  sync.Mutex
	key string
}

func (m *testMemKeyStore) BackendName() string { return "Test KeyStore" }
func (m *testMemKeyStore) Load() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.key, nil
}
func (m *testMemKeyStore) Save(secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.key = secret
	return nil
}
func (m *testMemKeyStore) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.key = ""
	return nil
}

func TestAITranslateSettingsPageAndSecurity(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")

	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	ks := &testMemKeyStore{}

	a := withRoots(&app{
		pages:           []*page{stub("推荐", 1)},
		settingsOpen:    true,
		settingsWasOpen: true,
		settingsPage:    settingsAITranslate,
	})
	a.contentTrans.keyStore = ks
	a.loadSettings(file)
	a.settingsOpen, a.settingsWasOpen, a.settingsPage = true, true, settingsAITranslate

	// Default must be OFF and auto-translate options OFF to avoid unexpected API costs.
	if a.contentTrans.cfg.Enabled || a.contentTrans.cfg.AutoComments || a.contentTrans.cfg.AutoDesc || a.contentTrans.cfg.AutoReplies {
		t.Fatalf("expected AI translation and all auto-translate toggles OFF by default: %+v", a.contentTrans.cfg)
	}

	tt := newTester(a)
	tt.Frame()
	if !tt.HasText("Dịch thuật AI") || !tt.HasText("Thông báo quyền riêng tư và chi phí") || !tt.HasText("OpenAI API Key") {
		t.Fatalf("Settings → Dịch thuật AI missing expected sections: %q", tt.Texts())
	}

	// Saving an API key must store it ONLY in OS KeyStore, NEVER in settings.json.
	const fakeSecret = "sk-test-secret-never-in-settings-json-99999"
	a.contentTrans.apiKeyDraft = fakeSecret
	a.saveOpenAIKey()
	if a.contentTrans.apiKeyDraft != "" {
		t.Fatal("apiKeyDraft must be cleared from memory after saving")
	}
	if loaded, _ := ks.Load(); loaded != fakeSecret {
		t.Fatalf("keystore did not receive saved secret: got %q", loaded)
	}
	// Enable after explicit consent and persist settings.json.
	a.contentTrans.cfg.ConsentAccepted = true
	a.contentTrans.cfg.Enabled = true
	flushTestSettings(t, a)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), fakeSecret) || strings.Contains(string(raw), "sk-test-secret") {
		t.Fatalf("SECURITY VIOLATION: plaintext API key written into settings.json: %s", string(raw))
	}
}

func TestAITranslateOpenAIEndToEndBatchCancelAndAllTypes(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")

	var (
		apiCalls       atomic.Int32
		maxBatchSeen   atomic.Int32
		failNext       atomic.Bool
		slowReqStarted = make(chan struct{}, 1)
		slowReqCancel  = make(chan struct{}, 1)
		slowMode       atomic.Bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.Error(w, "bad path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-unit-openai-key-123456" {
			http.Error(w, `{"error":{"message":"bad key"}}`, http.StatusUnauthorized)
			return
		}
		if slowMode.Load() {
			// Drain request body so net/http's HTTP/1.1 server starts its
			// background read and propagates client cancellation to r.Context().
			_, _ = io.Copy(io.Discard, r.Body)
			select {
			case slowReqStarted <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
				select {
				case slowReqCancel <- struct{}{}:
				default:
				}
			case <-time.After(3 * time.Second):
			}
			return
		}
		if failNext.Swap(false) {
			http.Error(w, `{"error":{"message":"rate limit","code":"rate_limit_exceeded"}}`, http.StatusTooManyRequests)
			return
		}

		var body struct {
			Model        string `json:"model"`
			Instructions string `json:"instructions"`
			Input        string `json:"input"`
			Store        bool   `json:"store"`
			Text         struct {
				Format struct {
					Type   string `json:"type"`
					Strict bool   `json:"strict"`
				} `json:"format"`
			} `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body.Store {
			t.Errorf("expected store=false on OpenAI Responses request")
		}
		if body.Text.Format.Type != "json_schema" || !body.Text.Format.Strict {
			t.Errorf("expected strict json_schema Structured Outputs, got %+v", body.Text.Format)
		}
		if body.Instructions != translate.PromptVietnamese {
			t.Errorf("expected exact verbatim PromptVietnamese")
		}

		var in struct {
			Items []translate.BatchItem `json:"items"`
		}
		if err := json.Unmarshal([]byte(body.Input), &in); err != nil {
			t.Errorf("decode input items: %v", err)
			http.Error(w, "bad input", http.StatusBadRequest)
			return
		}
		apiCalls.Add(1)
		for {
			cur := maxBatchSeen.Load()
			if int32(len(in.Items)) <= cur || maxBatchSeen.CompareAndSwap(cur, int32(len(in.Items))) {
				break
			}
		}

		type outItem struct {
			ID          string `json:"id"`
			Translation string `json:"translation"`
		}
		respItems := make([]outItem, 0, len(in.Items))
		for _, it := range in.Items {
			respItems = append(respItems, outItem{
				ID:          it.ID,
				Translation: "VI[" + it.ID + "]: " + it.Text,
			})
		}
		structured, _ := json.Marshal(struct {
			Items []outItem `json:"items"`
		}{Items: respItems})

		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "completed",
			"output_text": string(structured),
			"usage": map[string]any{
				"input_tokens":  120,
				"output_tokens": 80,
				"total_tokens":  200,
			},
		})
	}))
	defer srv.Close()

	ks := &testMemKeyStore{key: "sk-unit-openai-key-123456"}
	dir := t.TempDir()
	a := withRoots(&app{
		pages:  []*page{stub("推荐", 2)},
		posted: make(chan func(), 128),
	})
	a.cacheDir = dir
	a.settingsFile = filepath.Join(dir, "settings.json")
	a.contentTrans.keyStore = ks
	a.contentTrans.cfg = translate.Config{
		Enabled:         true,
		ConsentAccepted: true,
		Provider:        translate.ProviderOpenAI,
		Model:           "gpt-5.4-nano",
		Endpoint:        srv.URL + "/v1/responses",
		TargetLang:      "vi-VN",
		AutoComments:    true,
		AutoReplies:     true,
		AutoDesc:        true,
	}
	a.contentTrans.svc = translate.NewServiceWithOptions(a.contentTrans.cfg, srv.Client(), translate.Options{
		CachePath: filepath.Join(dir, "ai-cache.json"),
		UsagePath: filepath.Join(dir, "ai-usage.json"),
		KeyStore:  ks,
	})

	waitUntil := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for async AI translation")
			}
			select {
			case fn := <-a.posted:
				fn()
			case <-time.After(10 * time.Millisecond):
			}
		}
	}

	// 1. Batch translate 15 comments + replies in ONE OpenAI Responses API request (never 15 calls!).
	sh := &sheet{v: a.cur().list[0].v}
	a.sheet = sh
	for i := range 15 {
		sh.items = append(sh.items, dy.Comment{
			ID:   fmt.Sprintf("cm-%02d", i),
			Text: fmt.Sprintf("绝绝子 第%d条评论 🔥", i),
		})
	}
	sh.threads = map[string]*thread{
		"cm-00": {
			open:  true,
			items: []dy.Comment{{ID: "rep-01", Text: "笑死我了 哈哈哈哈"}},
		},
	}
	callsBefore := apiCalls.Load()
	a.aiTranslateAllVisibleComments(sh)
	waitUntil(func() bool { return a.contentTrans.inFlightBatches == 0 })

	if gotCalls := apiCalls.Load() - callsBefore; gotCalls != 1 {
		t.Fatalf("expected 16 comments+replies to batch into 1 OpenAI API request, got %d", gotCalls)
	}
	if maxBatchSeen.Load() < 15 {
		t.Fatalf("expected batch size >= 15, got %d", maxBatchSeen.Load())
	}
	for i := range 15 {
		id := fmt.Sprintf("cm-%02d", i)
		tr := sh.trans[id]
		if tr == nil || !tr.show || !strings.HasPrefix(tr.text, "VI["+id+"]:") || !strings.Contains(tr.text, "🔥") {
			t.Fatalf("comment %s misassigned or missing: %+v", id, tr)
		}
	}
	if tr := sh.trans["rep-01"]; tr == nil || !tr.show || !strings.HasPrefix(tr.text, "VI[rep-01]:") {
		t.Fatalf("reply rep-01 translation = %+v", tr)
	}

	// 2. Copy translation button hook + bilingual vs translation-only toggle.
	var copied string
	origCopy := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = origCopy }()
	a.copyTranslationText(sh.trans["cm-00"].text)
	if copied != sh.trans["cm-00"].text || a.toast != "已复制译文" {
		t.Fatalf("copyTranslationText failed: copied=%q toast=%q", copied, a.toast)
	}
	a.setContentTransBilingual(false)
	if a.contentTransBilingual() {
		t.Fatal("expected translation-only mode")
	}
	a.setContentTransBilingual(true)
	if !a.contentTransBilingual() {
		t.Fatal("expected bilingual mode")
	}

	// 3. Livestream title translation.
	a.toggleLiveTitleTranslation("douyu:123\x00今晚冲分上王者", "今晚冲分上王者")
	waitUntil(func() bool {
		tr := a.contentTrans.liveTitles["douyu:123\x00今晚冲分上王者"]
		return tr != nil && !tr.busy
	})
	if tr := a.contentTrans.liveTitles["douyu:123\x00今晚冲分上王者"]; tr == nil || !tr.show || tr.text == "" {
		t.Fatalf("livestream title translation = %+v", tr)
	}

	// 4. Video subtitle text cues batch translation via OpenAI Responses API.
	s := a.cur().list[0]
	s.subLoadedURL = "local:test.srt"
	cues := []tiktok.SubtitleCue{
		{Start: 0, End: time.Second, Text: "大家好欢迎来到我的频道"},
		{Start: time.Second, End: 2 * time.Second, Text: "今天给大家分享一个干货"},
	}
	a.translateSubtitleCues(s, "local:test.srt", cues)
	waitUntil(func() bool { return !s.subTranslating })
	if len(s.subTransCues) != 2 || !strings.HasPrefix(s.subTransCues[0].Text, "VI[sub_0]:") || !strings.HasPrefix(s.subTransCues[1].Text, "VI[sub_1]:") {
		t.Fatalf("subtitle cues translation = %+v", s.subTransCues)
	}

	// 5. Usage stats & cache count updated accurately.
	if usage := a.contentTrans.svc.Usage(); usage.TodayTokens == 0 || usage.TodayCostUSD <= 0 {
		t.Fatalf("expected non-zero token usage & estimated cost: %+v", usage)
	}
	if a.contentTrans.svc.CacheCount() < 18 {
		t.Fatalf("expected cached entries >= 18, got %d", a.contentTrans.svc.CacheCount())
	}

	// 6. Error handling & retry on 429 rate-limit.
	failNext.Store(true)
	// Also test retry on a brand-new uncached comment.
	cmRetry := dy.Comment{ID: "cm-retry", Text: "重试测试一条评论"}
	a.toggleCommentTranslation(sh, cmRetry)
	waitUntil(func() bool { return sh.trans["cm-retry"] != nil && !sh.trans["cm-retry"].busy })
	// Note: openAIResponsesProvider automatically retries transient 429 once;
	// so after a single 429, it recovers cleanly! Verify it succeeded on retry.
	if tr := sh.trans["cm-retry"]; tr == nil || !tr.show || !strings.HasPrefix(tr.text, "VI[0]:") {
		t.Fatalf("expected transient 429 to auto-retry and succeed: %+v", tr)
	}

	// 7. Switching videos immediately cancels obsolete in-flight OpenAI requests!
	slowMode.Store(true)
	s0 := a.cur().list[0]
	s0.v.Desc = "这是一个需要取消的旧视频简介"
	s0.descTrans, s0.descShowTrans, s0.descAutoTried = "", false, false
	a.aiEnsureAutoDesc(s0)
	select {
	case <-slowReqStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("slow OpenAI request did not start")
	}
	a.moveVideo(a.cur(), 1, 1, time.Now())
	select {
	case <-slowReqCancel:
	case <-time.After(2 * time.Second):
		t.Fatal("moveVideo did not cancel in-flight OpenAI request")
	}
	slowMode.Store(false)

	// 8. Offline operation without API key: localized Vietnamese UI works normally.
	offline := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	offline.contentTrans.keyStore = &testMemKeyStore{}
	t.Setenv("OPENAI_API_KEY", "")
	offTT := newTester(offline)
	offTT.Frame()
	if !offTT.HasText("Đề xuất") {
		t.Fatalf("offline Vietnamese UI failed to render without API key: %q", offTT.Texts())
	}
}

// TestVietnameseSettingsZeroSquishedText scrolls through every Settings page
// and mode group in Vietnamese and verifies that no label or description column
// gets squeezed into a narrow vertical 1-character-per-line column by a wide
// segmented control (such as "Nhấp đúp vào video").
func TestVietnameseSettingsZeroSquishedText(t *testing.T) {
	setUILang(langVietnamese)
	defer setUILang("")

	a := withRoots(&app{
		pages:           []*page{stub("推荐", 1)},
		settingsOpen:    true,
		settingsWasOpen: true,
		settingsPage:    settingsModes,
	})
	tt := newTesterSized(a, 1280, 820)
	tt.Frame()

	checkVisible := func(where string) {
		t.Helper()
		for _, n := range tt.AccessAll() {
			if n.Name == "" || n.Bounds.W <= 0 || n.Bounds.H <= 0 {
				continue
			}
			// A text node > 8 runes squeezed narrower than 60px and taller than 80px
			// indicates vertical 1-char-per-line wrapping caused by flexbox squeezing.
			if len([]rune(n.Name)) >= 8 && n.Bounds.W < 60 && n.Bounds.H > 80 {
				t.Errorf("%s: squished vertical text %q (bounds=%.1fx%.1f at %.1f,%.1f)",
					where, n.Name, n.Bounds.W, n.Bounds.H, n.Bounds.X, n.Bounds.Y)
			}
		}
	}

	for _, name := range settingsPageNames {
		if err := tt.Click(tl(name)); err != nil {
			t.Fatalf("click settings page %s: %v", tl(name), err)
		}
		tt.Frame()
		body, _ := tt.Find(tl(name))
		for step := range 10 {
			checkVisible(tl(name))
			tt.Scroll(body.X+350, body.Y+220, 0, 260)
			tt.Frame()
			_ = step
		}
	}

	// Specifically check Douyin's "Nhấp đúp vào video" row!
	if err := tt.Click(tl("各模式专属")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	body, _ := tt.Find(tl("各模式专属"))
	foundDoubleClick := false
	for range 12 {
		tt.Frame()
		checkVisible("Douyin settings")
		for _, n := range tt.AccessAll() {
			if n.Name == tl("双击视频画面") && n.Bounds.W > 0 {
				foundDoubleClick = true
				if n.Bounds.W < 120 {
					t.Fatalf("Nhấp đúp vào video label still too narrow: %.1fx%.1f", n.Bounds.W, n.Bounds.H)
				}
			}
		}
		tt.Scroll(body.X+350, body.Y+220, 0, 240)
	}
	if !foundDoubleClick {
		t.Fatal("did not encounter Nhấp đúp vào video row while scrolling Douyin settings")
	}
}
