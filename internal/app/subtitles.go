package app

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/aisub"
	"douyin/internal/dy"
	"douyin/internal/media"
	"douyin/internal/tiktok"
	"douyin/internal/translate"
)

// subSizes are 字幕大小's choices, each scaling the size the stage gives
// subtitles; every player's take it.
var subSizes = []struct {
	label string
	scale float32
}{{"小", 0.8}, {"标准", 1}, {"大", 1.25}, {"特大", 1.5}}

func (a *app) subtitleScale() float32 {
	for _, s := range subSizes {
		if s.scale == a.subSize {
			return s.scale
		}
	}
	return 1
}

// subtitleFont is the size of subtitles on a stage h high: 3.2% of it, as
// players grow captions with the picture, 15 at least, times 字幕大小.
func (a *app) subtitleFont(h float32) float32 {
	return max(15, h*0.032) * a.subtitleScale()
}

// subtitleSizeRow picks 字幕大小 at the foot of a subtitle menu.
func (a *app) subtitleSizeRow(c *ui.Context, key string) {
	ui.Box(c).FillWidth().Height(1).Margin(3, 0, 3, 0).Background(ui.RGBA(255, 255, 255, 0.12))
	ui.Row(c.Key(key)).Gap(3).Justify(ui.Center).Role(ui.RoleRadioGroup).Label(tl("字幕大小")).Children(func() {
		cur := a.subtitleScale()
		for _, s := range subSizes {
			on := s.scale == cur
			b := ui.ButtonBase(c.Key(key + ":" + s.label)).Role(ui.RoleRadio).Checked(on).Label(tl("字幕大小：" + s.label)).
				Height(26).PaddingX(8).Radius(6).Center().FocusRing(false)
			if on || b.Hovered() || b.FocusVisible() {
				b.Background(vid.press)
			}
			b.Children(func() {
				ui.Text(c, tl(s.label)).FontSize(12).FontWeight(boldWeight(onOff(on, 700, 500))).TextColor(onOff(on, vid.accent, vid.text)).SingleLine()
			})
			if b.Clicked() {
				a.subSize = s.scale
			}
		}
	})
}

func (a *app) preferredSubtitleLang() string {
	if a.subtitleLang != "" {
		return a.subtitleLang
	}
	if strings.EqualFold(a.ttRegion, "TW") || strings.EqualFold(a.ttRegion, "HK") {
		return "zh-Hant"
	}
	return "zh-Hans"
}

func (a *app) subtitleTranslateTarget() string {
	if a.contentTransEnabled() {
		return a.contentTranslateTarget()
	}
	if strings.EqualFold(a.ttRegion, "TW") || strings.EqualFold(a.ttRegion, "HK") {
		return "zh-TW"
	}
	return "zh-CN"
}

func subtitleLangMatchesTarget(trackLang, target string) bool {
	tl := translate.NormalizeTargetLang(trackLang)
	tt := translate.NormalizeTargetLang(target)
	return tl != "" && tt != "" && tl == tt
}

func isChineseSubtitleLang(lang string) bool {
	low := strings.ToLower(strings.TrimSpace(lang))
	return low == "zh-hans" || low == "zh-hant" || strings.HasPrefix(low, "zh")
}

// ensureSubtitle loads the selected WebVTT subtitle track for s over pure Go HTTP,
// and translates cues when auto-translation is enabled.
func (a *app) ensureSubtitle(s *slot) {
	if s == nil {
		return
	}
	// A local video's tracks are the .srt files beside it, read with its
	// bullet comments: listed in the menu whether subtitles are on or not.
	if sc := a.localSidecars(s); sc != nil && s.v.Subtitles == nil {
		s.v.Subtitles = sc.tracks
	}
	if a.subtitlesOff || !a.nativeSubs(s) {
		return
	}
	if s.subTrack < 0 || s.subTrack >= len(s.v.Subtitles) || (s.subLoadedURL == "" && !s.subPicked) {
		s.subTrack = tiktok.PickSubtitleTrack(s.v.Subtitles, a.preferredSubtitleLang())
		s.subPicked = true
	}
	if s.subTrack < 0 || s.subTrack >= len(s.v.Subtitles) {
		return
	}
	track := s.v.Subtitles[s.subTrack]
	if track.URL == "" {
		return
	}

	canTranslateTrack := (a.isTikTok() && !isChineseSubtitleLang(track.Lang)) ||
		(a.contentTransEnabled() && !subtitleLangMatchesTarget(track.Lang, a.contentTranslateTarget()))

	// If raw cues are already loaded, check whether we still need translation.
	if s.subLoadedURL == track.URL {
		if canTranslateTrack && !a.subTranslateOff && len(s.subRawCues) > 0 && len(s.subTransCues) == 0 && !s.subTranslating && !s.subTransFailed {
			a.translateSubtitleCues(s, track.URL, s.subRawCues)
		}
		return
	}
	if s.subLoading {
		return
	}
	fetch := a.fetchSubtitle
	if fetch == nil && a.tt != nil {
		fetch = a.tt.FetchSubtitle
	}
	if sc := s.sidecars; sc != nil && strings.HasPrefix(track.URL, localSubtitleScheme) {
		fetch = func(url string) ([]tiktok.SubtitleCue, error) { return sc.cuesOf(url), nil }
	}
	if fetch == nil {
		return
	}
	s.subLoading = true
	targetURL := track.URL
	wantTrans := canTranslateTrack && !a.subTranslateOff
	go func() {
		cues, err := fetch(targetURL)
		a.post(func() {
			s.subLoading = false
			s.subLoadedURL = targetURL
			if err != nil {
				return
			}
			s.subRawCues = cues
			s.subTransCues = nil
			s.subTransFailed = false
			if wantTrans && len(cues) > 0 && !a.subTranslateOff {
				a.translateSubtitleCues(s, targetURL, cues)
			}
		})
	}()
}

// nativeSubs reports whether s has subtitle tracks of its own: TikTok's, or
// the .srt files beside a local video. Only TikTok's translate.
func (a *app) nativeSubs(s *slot) bool {
	return s != nil && s.v.Live == nil && len(s.v.Subtitles) > 0 && (a.isTikTok() || isLocalVideo(s.v))
}

func originalSubtitleID(tracks []dy.SubtitleTrack, selected int) string {
	for _, tr := range tracks {
		if tr.Original && tr.ID != "" {
			return tr.ID
		}
	}
	if selected >= 0 && selected < len(tracks) && tracks[selected].ID != "" {
		return tracks[selected].ID
	}
	for _, tr := range tracks {
		if tr.ID != "" {
			return tr.ID
		}
	}
	return ""
}

// preferCustomText translates with the custom AI or local translator when
// one is ready, and with fallback (TikTok's or the free chain) otherwise or
// when it fails.
func (a *app) preferCustomText(fallback func(string, string) (string, error)) func(string, string) (string, error) {
	cfg, ok := a.customTranslation()
	if !ok {
		return fallback
	}
	return func(text, target string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		out, err := aisub.TranslateLines(ctx, cfg, target, []string{text})
		switch {
		case err == nil && out[0] == "":
			return text, nil // already in the target language
		case err == nil:
			return out[0], nil
		case fallback == nil:
			return "", err
		}
		log.Printf("custom translation failed, using built-in translation: %v", err)
		return fallback(text, target)
	}
}

// preferCustomCues is preferCustomText for a subtitle track.
func (a *app) preferCustomCues(fallback func([]tiktok.SubtitleCue, string) ([]tiktok.SubtitleCue, error)) func([]tiktok.SubtitleCue, string) ([]tiktok.SubtitleCue, error) {
	cfg, ok := a.customTranslation()
	if !ok {
		return fallback
	}
	return func(cues []tiktok.SubtitleCue, target string) ([]tiktok.SubtitleCue, error) {
		lines := make([]string, len(cues))
		for i, cue := range cues {
			lines[i] = cue.Text
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		values, err := aisub.TranslateLines(ctx, cfg, target, lines)
		if err != nil {
			if fallback == nil {
				return nil, err
			}
			log.Printf("custom subtitle translation failed, using built-in translation: %v", err)
			return fallback(cues, target)
		}
		out := slices.Clone(cues)
		for i, v := range values {
			if v != "" {
				out[i].Text = v
			}
		}
		return out, nil
	}
}

func (a *app) translateSubtitleCues(s *slot, trackURL string, cues []tiktok.SubtitleCue) {
	if s == nil || len(cues) == 0 || s.subTranslating {
		return
	}
	itemID := s.v.ID
	subID := originalSubtitleID(s.v.Subtitles, s.subTrack)
	baseCtx, gen := a.videoTranslationContext()
	fn := a.translateCues
	if fn == nil && a.contentTransEnabled() {
		fn = func(in []tiktok.SubtitleCue, target string) ([]tiktok.SubtitleCue, error) {
			lines := make([]string, len(in))
			for i, cue := range in {
				lines[i] = cue.Text
			}
			ctx, cancel := context.WithTimeout(baseCtx, 3*time.Minute)
			defer cancel()
			values, err := a.aiTranslateSubtitleCues(ctx, lines, target)
			if err != nil {
				return nil, err
			}
			out := slices.Clone(in)
			for i, v := range values {
				if v != "" {
					out[i].Text = v
				}
			}
			return out, nil
		}
	}
	if fn == nil {
		var fallback func([]tiktok.SubtitleCue, string) ([]tiktok.SubtitleCue, error)
		if a.tt != nil {
			fallback = func(in []tiktok.SubtitleCue, target string) ([]tiktok.SubtitleCue, error) {
				return a.tt.TranslateSubtitle(itemID, subID, in, target)
			}
		}
		fn = a.preferCustomCues(fallback)
	}
	if fn == nil {
		return
	}
	s.subTranslating = true
	target := a.subtitleTranslateTarget()
	copied := append([]tiktok.SubtitleCue(nil), cues...)
	go func() {
		translated, err := fn(copied, target)
		a.post(func() {
			s.subTranslating = false
			if errors.Is(err, context.Canceled) || gen != a.contentTrans.videoGen {
				return
			}
			if s.subLoadedURL != trackURL {
				return
			}
			if err != nil || len(translated) == 0 {
				s.subTransFailed = true
				return
			}
			s.subTransCues = translated
		})
	}()
}

func (a *app) activeSubtitleCues(s *slot) []tiktok.SubtitleCue {
	if s == nil {
		return nil
	}
	if !a.subTranslateOff && len(s.subTransCues) > 0 {
		return s.subTransCues
	}
	return s.subRawCues
}

// toggleDescTranslation translates s.v.Desc to the active target language or
// toggles back to the original caption without mutating s.v.Desc.
func (a *app) toggleDescTranslation(s *slot) {
	if s == nil || s.descTranslating {
		return
	}
	target := a.ytCommentTarget()
	if a.contentTransEnabled() {
		target = a.contentTranslateTarget()
	}
	if s.descTrans != "" && (s.descTransTarget == "" || s.descTransTarget == target) {
		s.descShowTrans = !s.descShowTrans
		return
	}
	desc := strings.TrimSpace(s.v.Desc)
	if desc == "" {
		return
	}
	if a.contentTransEnabled() {
		if cached, ok := a.contentTranslateService().LookupCache(desc, target); ok {
			s.descTrans, s.descTransTarget, s.descShowTrans, s.descTransFailed = cached, target, true, false
			return
		}
	} else if cached, ok := a.ttTrans.get(target, desc); ok {
		s.descTrans, s.descTransTarget, s.descShowTrans, s.descTransFailed = cached, target, true, false
		return
	}
	itemID := s.v.ID
	baseCtx, gen := a.videoTranslationContext()
	fn := a.translateText
	if fn == nil && a.contentTransEnabled() {
		fn = func(text, lang string) (string, error) {
			ctx, cancel := context.WithTimeout(baseCtx, 25*time.Second)
			defer cancel()
			out, _, err := a.contentTranslateText(ctx, text, lang)
			return out, err
		}
	}
	if fn == nil {
		var fallback func(string, string) (string, error)
		if a.tt != nil {
			fallback = func(text, target string) (string, error) {
				return a.tt.TranslateDescription(itemID, text, target)
			}
		}
		fn = a.preferCustomText(fallback)
	}
	if fn == nil {
		a.toast = "请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥"
		return
	}
	s.descTranslating, s.descTransFailed, s.descTransTarget = true, false, target
	go func() {
		translated, err := fn(desc, target)
		a.post(func() {
			s.descTranslating = false
			if errors.Is(err, context.Canceled) || gen != a.contentTrans.videoGen {
				return
			}
			if err != nil {
				s.descTransFailed = true
				a.toast = formatContentTransError(err)
				return
			}
			a.ttTrans.put(target, desc, translated)
			s.descTrans, s.descTransTarget, s.descTransFailed = strings.TrimSpace(translated), target, false
			s.descShowTrans = s.descTrans != ""
		})
	}()
}

// commentTrans is a comment's translation: on its way (busy), or
// come and shown below/in place of the text until 原文 is clicked.
type commentTrans struct {
	text       string
	target     string
	show, busy bool
	failed     bool
	autoTried  bool
}

// toggleCommentTranslation translates cm's text, or switches between the
// translation and the original once it has come (#51).
func (a *app) toggleCommentTranslation(sh *sheet, cm dy.Comment) {
	target := a.ytCommentTarget()
	if a.contentTransEnabled() {
		target = a.contentTranslateTarget()
	}
	t := sh.trans[cm.ID]
	if t != nil && t.target != "" && t.target != target {
		t = nil
	}
	switch {
	case t != nil && t.busy:
		return
	case t != nil && t.text != "":
		t.show = !t.show
		return
	}
	baseCtx, gen := a.videoTranslationContext()
	fn := a.translateText
	if fn == nil && a.contentTransEnabled() {
		fn = func(text, lang string) (string, error) {
			ctx, cancel := context.WithTimeout(baseCtx, 25*time.Second)
			defer cancel()
			out, _, err := a.contentTranslateText(ctx, text, lang)
			return out, err
		}
	}
	if fn == nil {
		var fallback func(string, string) (string, error)
		if a.tt != nil {
			fallback = a.tt.TranslateText
		}
		fn = a.preferCustomText(fallback)
	}
	if fn == nil {
		a.toast = "请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥"
		return
	}
	if sh.trans == nil {
		sh.trans = map[string]*commentTrans{}
	}
	trimmed := strings.TrimSpace(cm.Text)
	if a.contentTransEnabled() {
		if cached, ok := a.contentTranslateService().LookupCache(trimmed, target); ok {
			sh.trans[cm.ID] = &commentTrans{text: cached, target: target, show: true, autoTried: true}
			return
		}
	} else if cached, ok := a.ttTrans.get(target, trimmed); ok {
		sh.trans[cm.ID] = &commentTrans{text: cached, target: target, show: true, autoTried: true}
		return
	}
	t = &commentTrans{target: target, busy: true, autoTried: true}
	sh.trans[cm.ID] = t
	text := cm.Text
	go func() {
		translated, err := fn(text, target)
		a.post(func() {
			t.busy = false
			if errors.Is(err, context.Canceled) || gen != a.contentTrans.videoGen {
				t.autoTried = false
				return
			}
			if err != nil {
				t.failed = true
				a.toast = formatContentTransError(err)
				return
			}
			t.text = strings.TrimSpace(translated)
			a.ttTrans.put(target, strings.TrimSpace(text), t.text)
			t.target, t.failed, t.show = target, false, t.text != ""
		})
	}()
}

// subtitleOverlay renders the active WebVTT cue above the bottom caption/controls safe zone.
func (a *app) subtitleOverlay(c *ui.Context, s *slot, at time.Duration, bottomInset, stageH float32) {
	cues := a.activeSubtitleCues(s)
	if !a.nativeSubs(s) || a.subtitlesOff || a.clear || a.listen || len(cues) == 0 {
		return
	}
	text := tiktok.ActiveSubtitle(cues, at)
	if text == "" {
		return
	}
	ui.Row(c.Key("subtitle-layer")).Absolute().Left(84).Right(84).Bottom(bottomInset).
		Justify(ui.Center).AlignItems(ui.End).PassThrough().ZIndex(6).Children(func() {
		size := a.subtitleFont(stageH)
		ui.Box(c.Key("subtitle-pill")).MaxWidth(size*42).Padding(size*0.38, size*0.85).Radius(10).
			Background(ui.RGBA(0, 0, 0, 0.62)).PassThrough().Children(func() {
			ui.Text(c, tl(text)).FontSize(size).FontWeight(boldWeight(600)).TextColor(white).MaxLines(3).PassThrough()
		})
	})
}

func (a *app) slotAISubKey(s *slot) string {
	if s == nil || s.v.ID == "" {
		return ""
	}
	if a.isTikTok() {
		return "tt:" + s.v.ID
	}
	return "dy:" + s.v.ID
}

func (a *app) slotAISubSource(s *slot) aisub.StreamSource {
	if s == nil || s.v.ID == "" {
		return aisub.StreamSource{}
	}
	rawURL := s.v.PlayURL
	var opts media.StreamOptions
	if a.aiSub.wantsAI(a.slotAISubKey(s), false) && a.aiSub.cfg.Ready() {
		if s.v.Live != nil {
			opts = a.liveOptions()
		} else {
			opts = a.videoOptions(s.v)
		}
	}
	if s.v.Live != nil {
		if cands := liveCandidates(s.v, a.liveQuality, media.PreferH264); len(cands) > 0 {
			idx := min(max(s.stream, 0), len(cands)-1)
			rawURL = cands[idx]
		}
	}
	return aisub.StreamSource{
		Key:      a.slotAISubKey(s),
		URL:      rawURL,
		Headers:  opts.Headers,
		Client:   opts.Client,
		Live:     s.v.Live != nil,
		Duration: slotDuration(s),
		Media:    s.live,
	}
}

// subtitleMenu renders the player-bar caption toggle, auto-translate toggle,
// language picker, and AI real-time subtitle controls.
func (a *app) subtitleMenu(c *ui.Context, s *slot) {
	if s == nil || s.v.IsAlbum() {
		return
	}
	hasSubs := a.nativeSubs(s)
	translates := hasSubs && (a.isTikTok() || a.contentTransEnabled())
	label := "字幕"
	active := false
	switch {
	case a.aiSub.on:
		label, active = "AI 字幕", true
	case hasSubs && a.subtitlesOff:
		label = "字幕关"
	case translates && !a.subTranslateOff:
		label, active = onOff(a.contentTransEnabled(), "AI 翻译字幕", "中文字幕"), true
	case hasSubs:
		active = true
	}
	b := chip(c.Key("subtitle"), label, active)
	b.Label(tl("字幕：" + label)).Tooltip(tl("字幕：" + label))
	key := a.slotAISubKey(s)
	a.pickerMenu(c, "subtitle-menu", b, &a.subtitleOpen, 184, func() {
		offActive := !a.aiSub.on && (!hasSubs || a.subtitlesOff)
		if choice(c, "关闭字幕", offActive).Clicked() {
			a.subtitleOpen = false
			a.setAISubEnabled(false)
			if hasSubs {
				a.subtitlesOff = true
			}
		}
		if hasSubs {
			transChoice := onOff(a.contentTransEnabled(), "自动翻译字幕", "自动译为中文")
			if translates && choice(c, transChoice, !a.aiSub.on && !a.subtitlesOff && !a.subTranslateOff).Clicked() {
				a.subtitleOpen = false
				a.preferNativeSubtitles(key)
				a.subtitlesOff = false
				a.subTranslateOff = !a.subTranslateOff
				if !a.subTranslateOff {
					s.subTransFailed = false
					a.ensureSubtitle(s)
				}
			}
			for i, tr := range s.v.Subtitles {
				selected := !a.aiSub.on && !a.subtitlesOff && i == s.subTrack
				if choice(c, tr.Label, selected).Clicked() {
					a.subtitleOpen = false
					a.preferNativeSubtitles(key)
					a.subtitlesOff = false
					a.subtitleLang = tr.Lang
					s.subTrack = i
					s.subPicked = true
					if s.subLoadedURL != tr.URL {
						s.subLoadedURL = ""
						s.subRawCues = nil
						s.subTransCues = nil
						s.subTransFailed = false
						a.ensureSubtitle(s)
					}
				}
			}
		}
		a.aiSubMenuItems(c, "dy-sub", func() { a.subtitleOpen = false }, nil)
		a.subtitleSizeRow(c, "subtitle-size")
	})
}
