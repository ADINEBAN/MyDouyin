package i18n

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDefaultLanguageIsVietnamese(t *testing.T) {
	if DefaultLanguage != LangVI {
		t.Fatalf("DefaultLanguage = %q, want %q", DefaultLanguage, LangVI)
	}
	if NormalizeLanguage("") != LangVI {
		t.Fatalf("NormalizeLanguage(\"\") = %q, want %q", NormalizeLanguage(""), LangVI)
	}
	if NormalizeLanguage("vi") != LangVI || NormalizeLanguage("vi_VN") != LangVI {
		t.Fatalf("failed to normalize Vietnamese tags")
	}
	if NormalizeLanguage("en") != LangEN || NormalizeLanguage("en-US") != LangEN {
		t.Fatalf("failed to normalize English tags")
	}
	if NormalizeLanguage("zh") != LangZH || NormalizeLanguage("zh-Hans") != LangZH || NormalizeLanguage("zh-CN") != LangZH {
		t.Fatalf("failed to normalize Simplified Chinese tags")
	}
	if NormalizeLanguage("zh-Hant") != LangZHTW || NormalizeLanguage("zh-TW") != LangZHTW {
		t.Fatalf("failed to normalize Traditional Chinese tags")
	}
}

func TestLocaleCatalogParityPlaceholdersAndUTF8(t *testing.T) {
	t.Parallel()
	store := loadStore()
	if len(store.vi) == 0 || len(store.en) == 0 || len(store.zh) == 0 {
		t.Fatalf("empty locale catalog: vi=%d en=%d zh=%d", len(store.vi), len(store.en), len(store.zh))
	}

	// Verify exact key parity across all 3 embedded JSON files.
	for k := range store.zh {
		if _, ok := store.vi[k]; !ok {
			t.Errorf("key %q missing in vi-VN.json", k)
		}
		if _, ok := store.en[k]; !ok {
			t.Errorf("key %q missing in en-US.json", k)
		}
	}
	for k := range store.vi {
		if _, ok := store.zh[k]; !ok {
			t.Errorf("extra key %q in vi-VN.json missing from zh-CN.json", k)
		}
	}
	for k := range store.en {
		if _, ok := store.zh[k]; !ok {
			t.Errorf("extra key %q in en-US.json missing from zh-CN.json", k)
		}
	}

	// Verify UTF-8 validity, non-empty values, placeholder parity, and no leftover Han in vi-VN.
	allowHanKeys := map[string]bool{
		"settings.simplified_chinese":  true,
		"settings.traditional_chinese": true,
	}
	hanErrors := 0
	for k, zhVal := range store.zh {
		viVal := store.vi[k]
		enVal := store.en[k]
		if !utf8.ValidString(viVal) || !utf8.ValidString(enVal) || !utf8.ValidString(zhVal) {
			t.Errorf("invalid UTF-8 for key %q", k)
		}
		if strings.TrimSpace(viVal) == "" {
			t.Errorf("empty vi-VN value for key %q", k)
		}
		if strings.TrimSpace(enVal) == "" {
			t.Errorf("empty en-US value for key %q", k)
		}
		if strings.TrimSpace(zhVal) == "" {
			t.Errorf("empty zh-CN value for key %q", k)
		}

		zhVerbs := ExtractFormatVerbs(zhVal)
		viVerbs := ExtractFormatVerbs(viVal)
		if !verbsCompatible(zhVerbs, viVerbs) {
			t.Errorf("placeholder mismatch for key %q: zh=%v vi=%v (zh=%q vi=%q)", k, zhVerbs, viVerbs, zhVal, viVal)
		}

		if HasHan(viVal) && !allowHanKeys[k] && !isIntentionalHanLiteral(viVal) {
			hanErrors++
			if hanErrors <= 25 {
				t.Errorf("leftover Han characters in vi-VN[%q] = %q (zh=%q)", k, viVal, zhVal)
			}
		}
	}
	if hanErrors > 25 {
		t.Errorf("...and %d more leftover Han entries in vi-VN.json", hanErrors-25)
	}
}

func verbsCompatible(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	// Sort verb types (last char) so reordered %[1]s / %[2]d templates pass.
	norm := func(vs []string) []byte {
		out := make([]byte, len(vs))
		for i, v := range vs {
			out[i] = v[len(v)-1]
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(norm(a), norm(b))
}

func isIntentionalHanLiteral(s string) bool {
	// Language native names, font family names, or explicit Chinese example markers
	for _, tok := range []string{"简体中文", "繁體中文", "中文", "繁体", "简体", "霞鹜文楷", "苹方-简", "苹方", "微软雅黑", "思源黑体", "抖音号", "合集", "弹幕"} {
		s = strings.ReplaceAll(s, tok, "")
	}
	return !HasHan(s)
}

func TestParseStrictJSONRejectsDuplicates(t *testing.T) {
	t.Parallel()
	_, err := ParseStrictJSON([]byte(`{"a": "one", "a": "two"}`))
	if err == nil {
		t.Fatal("ParseStrictJSON accepted duplicate keys")
	}
	m, err := ParseStrictJSON([]byte(`{"nav.home": "Trang chủ", "common.save": "Lưu"}`))
	if err != nil {
		t.Fatalf("ParseStrictJSON valid input failed: %v", err)
	}
	if m["nav.home"] != "Trang chủ" || m["common.save"] != "Lưu" {
		t.Fatalf("unexpected parsed map: %v", m)
	}
}

func TestCoreSemanticKeysAndFallback(t *testing.T) {
	prev := Language()
	defer SetLanguage(prev)

	SetLanguage(LangVI)
	checks := map[string]string{
		"nav.home":           "Trang chủ",
		"nav.recommend":      "Đề xuất",
		"nav.following":      "Đang theo dõi",
		"nav.friends":        "Bạn bè",
		"nav.live":           "LIVE",
		"nav.explore":        "Khám phá",
		"nav.profile":        "Cá nhân",
		"nav.messages":       "Tin nhắn",
		"nav.notifications":  "Thông báo",
		"nav.settings":       "Cài đặt",
		"search.placeholder": "Tìm kiếm",
		"video.like":         "Thích",
		"video.comment":      "Bình luận",
		"video.share":        "Chia sẻ",
		"video.download":     "Tải xuống",
		"video.favorite":     "Yêu thích",
		"user.follow":        "Theo dõi",
		"user.unfollow":      "Bỏ theo dõi",
		"auth.login":         "Đăng nhập",
		"auth.logout":        "Đăng xuất",
		"common.confirm":     "Xác nhận",
		"common.cancel":      "Hủy",
		"common.save":        "Lưu",
		"common.loading":     "Đang tải...",
		"common.retry":       "Thử lại",
	}
	for k, want := range checks {
		if got := T(k); got != want {
			t.Errorf("T(%q) = %q, want %q", k, got, want)
		}
	}

	// Missing key falls back cleanly to key itself without panicking.
	if got := T("nonexistent.test.key"); got != "nonexistent.test.key" {
		t.Errorf("missing key fallback = %q, want key", got)
	}
}

func TestTranslateSourceAndTemplates(t *testing.T) {
	prev := Language()
	defer SetLanguage(prev)

	SetLanguage(LangVI)
	if got := TranslateSource("设置"); got != "Cài đặt" {
		t.Errorf("TranslateSource(\"设置\") = %q, want Cài đặt", got)
	}
	if got := TranslateSource("推荐"); got != "Đề xuất" {
		t.Errorf("TranslateSource(\"推荐\") = %q, want Đề xuất", got)
	}
	// Unknown user title stays untouched.
	if got := TranslateSource("一条视频的标题"); got != "一条视频的标题" {
		t.Errorf("unknown title mutated: %q", got)
	}
	// Formatted template resolves cleanly.
	if got := TranslateSource("共 12 集"); HasHan(got) || !strings.Contains(got, "12") {
		t.Errorf("TranslateSource(\"共 12 集\") = %q, want Vietnamese with 12", got)
	}

	SetLanguage(LangEN)
	if got := TranslateSource("设置"); got != "Settings" {
		t.Errorf("EN TranslateSource(\"设置\") = %q, want Settings", got)
	}

	SetLanguage(LangZH)
	if got := TranslateSource("设置"); got != "设置" {
		t.Errorf("ZH TranslateSource(\"设置\") = %q, want 设置", got)
	}

	SetLanguage(LangZHTW)
	if got := TranslateSource("设置"); got != "設置" {
		t.Errorf("ZHTW TranslateSource(\"设置\") = %q, want 設置", got)
	}
}

func TestLocaleFormatting(t *testing.T) {
	t.Parallel()
	// Counts in Vietnamese
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{0, "0"},
		{999, "999"},
		{10_000, "10 N"},
		{12_345, "12,3 N"},
		{100_000, "100 N"},
		{1_000_000, "1 Tr"},
		{100_000_000, "100 Tr"},
		{1_200_000_000, "1,2 Tỷ"},
	} {
		if got := FormatCountFor(LangVI, tc.n); got != tc.want {
			t.Errorf("FormatCountFor(vi, %d) = %q, want %q", tc.n, got, tc.want)
		}
	}
	if got := FormatCountFor(LangEN, 12_345); got != "12.3K" {
		t.Errorf("FormatCountFor(en, 12345) = %q, want 12.3K", got)
	}
	if got := FormatCountFor(LangZH, 10_000); got != "1.0万" {
		t.Errorf("FormatCountFor(zh, 10000) = %q, want 1.0万", got)
	}

	// Dates, times, and relative time in Vietnamese
	now := time.Date(2027, 1, 15, 14, 30, 0, 0, time.Local)
	if got := FormatDateFor(LangVI, now); got != "15/01/2027" {
		t.Errorf("FormatDateFor(vi) = %q, want 15/01/2027", got)
	}
	if got := FormatTime(now, false); got != "14:30" {
		t.Errorf("FormatTime = %q, want 14:30", got)
	}
	if got := FormatStageClockFor(LangVI, now, true, false, false); got != "15/01/2027 14:30" {
		t.Errorf("FormatStageClockFor(vi) = %q, want 15/01/2027 14:30", got)
	}

	relCases := []struct {
		ago  time.Duration
		want string
	}{
		{20 * time.Second, "Vừa xong"},
		{5 * time.Minute, "5 phút trước"},
		{2 * time.Hour, "2 giờ trước"},
		{30 * time.Hour, "Hôm qua"},
		{3 * 24 * time.Hour, "3 ngày trước"},
		{9 * 24 * time.Hour, "1 tuần trước"},
		{20 * 24 * time.Hour, "26/12/2026"},
	}
	for _, tc := range relCases {
		if got := FormatRelativeTimeFor(LangVI, now.Add(-tc.ago), now); got != tc.want {
			t.Errorf("FormatRelativeTimeFor(vi, -%v) = %q, want %q", tc.ago, got, tc.want)
		}
	}
}

func TestThreadSafeLanguageSwitching(t *testing.T) {
	prev := Language()
	defer SetLanguage(prev)

	langs := []string{LangVI, LangEN, LangZH, LangZHTW}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 200 {
				SetLanguage(langs[(id+i)%len(langs)])
				_ = T("nav.home")
				_ = TranslateSource("推荐")
				_ = TranslateSource("共 12 集")
				_ = FormatCount(125_000)
			}
		}(g)
	}
	wg.Wait()
}
