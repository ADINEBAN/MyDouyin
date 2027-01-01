package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/dy"
	"douyin/internal/i18n"
	"douyin/internal/translate"
)

// aiCommentJob tracks a single queued comment or reply awaiting batch dispatch
// to OpenAI Responses API. Lives strictly on the UI goroutine.
type aiCommentJob struct {
	sh     *sheet
	id     string
	text   string
	target string
	tr     *commentTrans
}

// contentTransState owns the independent, opt-in OpenAI Responses API content
// translation service for comments, replies, video descriptions, user bios,
// livestream titles, and video subtitles, along with its dedicated Settings UI.
type contentTransState struct {
	cfg translate.Config
	svc *translate.Service

	// keyStore overrides translate.DefaultKeyStore() when non-nil (for tests).
	keyStore translate.KeyStore

	// Per-video cancellable context: cancelled immediately on video switch or
	// mode exit so obsolete OpenAI requests abort cleanly.
	videoCtx    context.Context
	videoCancel context.CancelFunc
	videoGen    uint64

	// Batch queue for visible auto-translated comments/replies (UI goroutine).
	pendingComments []aiCommentJob
	inFlightBatches int

	// Cached UI states for bios and MyLive room titles.
	bio        map[string]*commentTrans // key: userID + "\x00" + signature
	liveTitles map[string]*commentTrans // key: platform:roomID + "\x00" + title

	// Settings → Dịch thuật AI ephemeral UI state (API key draft is cleared as
	// soon as it is saved into Windows Credential Manager / macOS Keychain).
	apiKeyDraft    string
	apiKeyBox      ui.Handle
	showKey        bool
	customModel    bool
	customModelBox ui.Handle
	endpointBox    ui.Handle
	consentPending bool
	testBusy       bool
	testGen        int
	testOK         bool
	testMsg        string
	keySavedNotice string
}

type aiModelChoice struct {
	id    string
	label string
}

var aiModelChoices = []aiModelChoice{
	{id: "gpt-5.4-nano", label: "gpt-5.4-nano（推荐 · 低成本高速）"},
	{id: "gpt-5.4-mini", label: "gpt-5.4-mini（高语境还原）"},
	{id: "gpt-5.4", label: "gpt-5.4（高质量润色）"},
}

const aiCustomModelLabel = "自定义模型…"

type aiTargetLangChoice struct {
	code  string
	label string
}

var aiTargetLangChoices = []aiTargetLangChoice{
	{code: i18n.LangVI, label: "Tiếng Việt"},
	{code: i18n.LangEN, label: "English"},
	{code: i18n.LangZH, label: "简体中文"},
	{code: i18n.LangZHTW, label: "繁體中文"},
}

type aiDailyLimitChoice struct {
	limit int64
	label string
}

var aiDailyLimitChoices = []aiDailyLimitChoice{
	{limit: 50_000, label: "50,000 Token / 天"},
	{limit: 100_000, label: "100,000 Token / 天"},
	{limit: 200_000, label: "200,000 Token / 天（默认）"},
	{limit: 500_000, label: "500,000 Token / 天"},
	{limit: 1_000_000, label: "1,000,000 Token / 天"},
	{limit: -1, label: "不限制"},
}

func (a *app) contentTransKeyStore() translate.KeyStore {
	if a.contentTrans.keyStore != nil {
		return a.contentTrans.keyStore
	}
	return translate.DefaultKeyStore()
}

func (a *app) contentTranslateService() *translate.Service {
	if a.contentTrans.svc == nil {
		var cachePath, usagePath string
		if a.cacheDir != "" {
			cachePath = filepath.Join(a.cacheDir, "ai-translate-cache.json")
		}
		if a.settingsFile != "" {
			usagePath = filepath.Join(filepath.Dir(a.settingsFile), "ai-translate-usage.json")
		}
		a.contentTrans.svc = translate.NewServiceWithOptions(a.contentTrans.cfg, nil, translate.Options{
			CachePath:     cachePath,
			UsagePath:     usagePath,
			KeyStore:      a.contentTransKeyStore(),
			MaxConcurrent: translate.DefaultMaxWorkers,
		})
	} else {
		a.contentTrans.svc.SetConfig(a.contentTrans.cfg)
	}
	return a.contentTrans.svc
}

func (a *app) flushContentTranslateCache() {
	if a.contentTrans.svc != nil {
		_ = a.contentTrans.svc.FlushCache()
	}
}

func (a *app) contentTransEnabled() bool {
	return a.contentTrans.cfg.Enabled
}

func (a *app) contentTransBilingual() bool {
	return a.contentTrans.cfg.ShowBilingual()
}

func (a *app) setContentTransBilingual(on bool) {
	v := on
	a.contentTrans.cfg.Bilingual = &v
	if a.contentTrans.svc != nil {
		a.contentTrans.svc.SetConfig(a.contentTrans.cfg)
	}
}

func (a *app) savedContentTranslate() *translate.Config {
	cfg := a.contentTrans.cfg.Normalized()
	cfg.APIKey = "" // Defense in depth: never serialize plaintext API keys.
	var def translate.Config
	if cfg.Equal(def) {
		return nil
	}
	return &cfg
}

// contentTranslateTarget returns the configured target language for AI
// translation (defaulting to Vietnamese vi-VN).
func (a *app) contentTranslateTarget() string {
	if t := strings.TrimSpace(a.contentTrans.cfg.TargetLang); t != "" {
		return t
	}
	switch uiLang() {
	case langVietnamese:
		return i18n.LangVI
	case langEnglish:
		return i18n.LangEN
	case langTraditional:
		return i18n.LangZHTW
	default:
		return i18n.LangZH
	}
}

// videoTranslationContext returns the active per-video cancellable context and
// its generation counter. Switching videos calls cancelVideoTranslations(),
// immediately aborting any obsolete in-flight OpenAI requests.
func (a *app) videoTranslationContext() (context.Context, uint64) {
	if a.contentTrans.videoCtx == nil || a.contentTrans.videoCtx.Err() != nil {
		a.contentTrans.videoCtx, a.contentTrans.videoCancel = context.WithCancel(context.Background())
	}
	return a.contentTrans.videoCtx, a.contentTrans.videoGen
}

// cancelVideoTranslations aborts all in-flight video description, comment, and
// subtitle translation requests belonging to the previous video and clears any
// un-dispatched comment queue entries.
func (a *app) cancelVideoTranslations() {
	a.contentTrans.videoGen++
	if a.contentTrans.videoCancel != nil {
		a.contentTrans.videoCancel()
		a.contentTrans.videoCancel = nil
		a.contentTrans.videoCtx = nil
	}
	for _, job := range a.contentTrans.pendingComments {
		if job.tr != nil {
			job.tr.busy = false
			job.tr.autoTried = false
		}
	}
	a.contentTrans.pendingComments = nil
}

// captionCanTranslate reports whether a video description or livestream caption
// should display a "See translation" button.
func (a *app) captionCanTranslate(s *slot) bool {
	if s == nil || strings.TrimSpace(s.v.Desc) == "" {
		return false
	}
	if a.isTikTok() && ytCommentNeedsTranslation(s.v.Desc, a.ytCommentTarget()) {
		return true
	}
	if a.contentTransEnabled() && translate.NeedsTranslation(s.v.Desc, a.contentTranslateTarget()) {
		return true
	}
	return false
}

// commentCanTranslate reports whether a comment or reply should display a
// "See translation" button.
func (a *app) commentCanTranslate(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	if a.isTikTok() && ytCommentNeedsTranslation(text, a.ytCommentTarget()) {
		return true
	}
	if a.contentTransEnabled() && translate.NeedsTranslation(text, a.contentTranslateTarget()) {
		return true
	}
	return false
}

// bioCanTranslate reports whether a user bio should display a "See translation" button.
func (a *app) bioCanTranslate(sig string) bool {
	if strings.TrimSpace(sig) == "" {
		return false
	}
	return a.contentTransEnabled() && translate.NeedsTranslation(sig, a.contentTranslateTarget())
}

// liveTitleCanTranslate reports whether a MyLive room title should show an AI
// translation toggle.
func (a *app) liveTitleCanTranslate(title string) bool {
	if strings.TrimSpace(title) == "" {
		return false
	}
	return a.contentTransEnabled() && translate.NeedsTranslation(title, a.contentTranslateTarget())
}

// contentTransButtonLabel returns the canonical action label for video
// descriptions, comments, replies, bios, or livestream titles.
func contentTransButtonLabel(busy, show, failed, hasText bool) string {
	switch {
	case busy:
		return "翻译中…"
	case show && hasText:
		return "查看原文"
	case failed:
		return "重试翻译"
	default:
		return "查看翻译"
	}
}

func (a *app) descTranslateLabel(s *slot, compact bool) string {
	if a.isTikTok() && !a.contentTransEnabled() {
		return a.ttDescTranslateLabel(s, compact)
	}
	return contentTransButtonLabel(s.descTranslating, s.descShowTrans, s.descTransFailed, s.descTrans != "")
}

func (a *app) commentTranslateLabel(tr *commentTrans) string {
	if a.isTikTok() && !a.contentTransEnabled() {
		return a.ttCommentTranslateLabel(tr)
	}
	if tr == nil {
		return "查看翻译"
	}
	return contentTransButtonLabel(tr.busy, tr.show, tr.failed, tr.text != "")
}

// formatContentTransError maps translate sentinel errors to clear, localized
// user-facing messages with any accidental API key redacted.
func formatContentTransError(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, translate.ErrNotConfigured), errors.Is(err, translate.ErrDisabled), errors.Is(err, translate.ErrMissingAPIKey), errors.Is(err, translate.ErrMissingEndpoint):
		return "请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥"
	case errors.Is(err, translate.ErrUnauthorized):
		return "OpenAI API 密钥无效或已过期，请在「设置 → AI 翻译」中检查"
	case errors.Is(err, translate.ErrModelDeprecated):
		return "所选 OpenAI 模型已停用或不可用，请在「设置 → AI 翻译」中切换为 gpt-5.4-nano 等现役模型"
	case errors.Is(err, translate.ErrQuotaExceeded):
		return "OpenAI 账户额度不足，请检查 OpenAI 账单与余额"
	case errors.Is(err, translate.ErrRateLimited):
		return "OpenAI 请求频率受限，请稍后重试"
	case errors.Is(err, translate.ErrDailyLimitReached):
		return "已达到今日 Token 使用上限，可在「设置 → AI 翻译」中调整"
	case errors.Is(err, translate.ErrTimeout):
		return "AI 翻译请求超时，请稍后重试"
	case errors.Is(err, translate.ErrNetwork):
		return "网络连接异常，无法连接 OpenAI 服务"
	default:
		clean := translate.RedactSecretError(err)
		return "翻译失败：" + clean.Error()
	}
}

func (a *app) copyTranslationText(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if err := copyText(text); err != nil {
		a.toast = "复制译文失败：" + err.Error()
		return
	}
	a.toast = "已复制译文"
}

// contentTranslateText executes a single translation through the independent
// OpenAI TranslationService if enabled, returning (translated, usedService, err).
func (a *app) contentTranslateText(ctx context.Context, text, target string) (string, bool, error) {
	if a.translateText != nil {
		v, err := a.translateText(text, target)
		return v, true, err
	}
	if !a.contentTransEnabled() {
		return "", false, nil
	}
	svc := a.contentTranslateService()
	res, err := svc.Translate(ctx, text, target)
	if err != nil {
		return "", true, err
	}
	if res.Skipped {
		return text, true, nil
	}
	return res.Text, true, nil
}

// aiEnsureAutoDesc automatically translates the current video's description
// (or livestream title) when AutoDesc is enabled, cancelling cleanly if the
// user switches away before OpenAI responds.
func (a *app) aiEnsureAutoDesc(s *slot) {
	if !a.contentTransEnabled() || !a.contentTrans.cfg.AutoDesc || s == nil {
		return
	}
	desc := strings.TrimSpace(s.v.Desc)
	target := a.contentTranslateTarget()
	if !translate.NeedsTranslation(desc, target) {
		return
	}
	if s.descTransTarget != "" && s.descTransTarget != target {
		s.descTrans, s.descTransTarget, s.descShowTrans, s.descTransFailed, s.descAutoTried = "", "", false, false, false
	}
	if s.descTrans != "" || s.descTranslating || s.descAutoTried {
		return
	}
	if cached, ok := a.contentTranslateService().LookupCache(desc, target); ok {
		s.descTrans, s.descTransTarget, s.descShowTrans, s.descTransFailed, s.descAutoTried = cached, target, true, false, true
		return
	}
	if a.translateText == nil {
		ok, _ := a.contentTranslateService().KeyStatus()
		if !ok && strings.TrimSpace(a.contentTrans.cfg.Endpoint) == "" {
			return
		}
	}
	s.descTranslating, s.descTransFailed, s.descAutoTried, s.descTransTarget = true, false, true, target
	baseCtx, gen := a.videoTranslationContext()
	go func() {
		ctx, cancel := context.WithTimeout(baseCtx, 25*time.Second)
		translated, _, err := a.contentTranslateText(ctx, desc, target)
		cancel()
		a.post(func() {
			s.descTranslating = false
			if errors.Is(err, context.Canceled) || gen != a.contentTrans.videoGen {
				s.descAutoTried = false
				return
			}
			translated = strings.TrimSpace(translated)
			if err != nil || translated == "" {
				s.descTransFailed = true
				return
			}
			s.descTrans, s.descTransTarget, s.descTransFailed = translated, target, false
			s.descShowTrans = true
		})
	}()
}

// aiEnsureAutoComment queues a currently visible comment or reply for batched
// OpenAI translation when AutoComments / AutoReplies is enabled. Because
// commentText only runs for rows visible in the virtualized ui.List, scrolled-
// away comments are never needlessly translated.
func (a *app) aiEnsureAutoComment(sh *sheet, cm dy.Comment, isReply bool) {
	if !a.contentTransEnabled() || sh == nil || cm.ID == "" {
		return
	}
	if isReply && !a.contentTrans.cfg.AutoReplies {
		return
	}
	if !isReply && !a.contentTrans.cfg.AutoComments {
		return
	}
	text := strings.TrimSpace(cm.Text)
	target := a.contentTranslateTarget()
	if !translate.NeedsTranslation(text, target) {
		return
	}
	if sh.trans == nil {
		sh.trans = map[string]*commentTrans{}
	}
	tr := sh.trans[cm.ID]
	if tr != nil && tr.target != "" && tr.target != target {
		delete(sh.trans, cm.ID)
		tr = nil
	}
	if tr != nil && (tr.busy || tr.text != "" || tr.autoTried) {
		return
	}
	if cached, ok := a.contentTranslateService().LookupCache(text, target); ok {
		sh.trans[cm.ID] = &commentTrans{text: cached, target: target, show: true, autoTried: true}
		return
	}
	if a.translateText == nil {
		ok, _ := a.contentTranslateService().KeyStatus()
		if !ok && strings.TrimSpace(a.contentTrans.cfg.Endpoint) == "" {
			return
		}
	}
	tr = &commentTrans{target: target, busy: true, autoTried: true}
	sh.trans[cm.ID] = tr
	a.contentTrans.pendingComments = append(a.contentTrans.pendingComments, aiCommentJob{
		sh:     sh,
		id:     cm.ID,
		text:   text,
		target: target,
		tr:     tr,
	})
}

// aiFlushCommentQueue dispatches pending visible comment/reply jobs in batches
// of up to 20 items per OpenAI Responses API request, respecting concurrency
// limits and cancelling cleanly on video switch.
func (a *app) aiFlushCommentQueue() {
	if !a.contentTransEnabled() || len(a.contentTrans.pendingComments) == 0 {
		return
	}
	svc := a.contentTranslateService()
	for a.contentTrans.inFlightBatches < translate.DefaultMaxWorkers && len(a.contentTrans.pendingComments) > 0 {
		var batch []aiCommentJob
		var target string
		rem := a.contentTrans.pendingComments[:0]
		batchChars := 0
		for _, job := range a.contentTrans.pendingComments {
			if a.sheet != job.sh {
				job.tr.busy, job.tr.autoTried = false, false
				continue
			}
			if cached, ok := svc.LookupCache(job.text, job.target); ok {
				job.tr.busy, job.tr.failed, job.tr.text, job.tr.target, job.tr.show = false, false, cached, job.target, true
				continue
			}
			if len(batch) < translate.BatchMaxItems && (target == "" || target == job.target) && (len(batch) == 0 || batchChars+len(job.text) <= translate.BatchMaxChars) {
				target = job.target
				batch = append(batch, job)
				batchChars += len(job.text)
			} else {
				rem = append(rem, job)
			}
		}
		a.contentTrans.pendingComments = rem
		if len(batch) == 0 {
			return
		}
		a.dispatchAICommentBatch(batch, target, false)
	}
}

// aiTranslateAllVisibleComments translates all currently loaded comments and
// expanded replies in sh in batched 10–20 item OpenAI Responses API requests.
func (a *app) aiTranslateAllVisibleComments(sh *sheet) {
	if sh == nil {
		return
	}
	if !a.contentTransEnabled() {
		a.toast = "请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥"
		return
	}
	target := a.contentTranslateTarget()
	svc := a.contentTranslateService()
	if sh.trans == nil {
		sh.trans = map[string]*commentTrans{}
	}

	var jobs []aiCommentJob
	enqueue := func(cm dy.Comment) {
		if cm.ID == "" {
			return
		}
		text := strings.TrimSpace(cm.Text)
		if !translate.NeedsTranslation(text, target) {
			return
		}
		tr := sh.trans[cm.ID]
		if tr != nil && tr.target != "" && tr.target != target {
			tr = nil
		}
		if tr != nil && tr.busy {
			return
		}
		if tr != nil && tr.text != "" {
			tr.show = true
			return
		}
		if cached, ok := svc.LookupCache(text, target); ok {
			sh.trans[cm.ID] = &commentTrans{text: cached, target: target, show: true, autoTried: true}
			return
		}
		tr = &commentTrans{target: target, busy: true, autoTried: true}
		sh.trans[cm.ID] = tr
		jobs = append(jobs, aiCommentJob{
			sh:     sh,
			id:     cm.ID,
			text:   text,
			target: target,
			tr:     tr,
		})
	}

	for _, cm := range sh.items {
		enqueue(cm)
		if th := sh.threads[cm.ID]; th != nil && th.open {
			n := len(th.items)
			if !a.isTikTok() {
				n = th.visibleReplies()
			}
			for _, rep := range th.items[:n] {
				enqueue(rep)
			}
		}
	}
	if len(jobs) == 0 {
		return
	}
	a.dispatchAICommentBatch(jobs, target, true)
}

func (a *app) dispatchAICommentBatch(jobs []aiCommentJob, target string, showErrToast bool) {
	if len(jobs) == 0 {
		return
	}
	svc := a.contentTranslateService()
	customFn := a.translateText
	baseCtx, gen := a.videoTranslationContext()

	reqItems := make([]translate.BatchItem, len(jobs))
	for i, j := range jobs {
		reqItems[i] = translate.BatchItem{ID: j.id, Text: j.text}
	}

	a.contentTrans.inFlightBatches++
	go func() {
		ctx, cancel := context.WithTimeout(baseCtx, 45*time.Second)
		defer cancel()

		var (
			resMap map[string]translate.Result
			err    error
		)
		if customFn != nil {
			resMap = make(map[string]translate.Result, len(reqItems))
			for _, it := range reqItems {
				if ctx.Err() != nil {
					err = ctx.Err()
					break
				}
				v, e := customFn(it.Text, target)
				if e != nil {
					if err == nil {
						err = e
					}
					continue
				}
				resMap[it.ID] = translate.Result{Text: strings.TrimSpace(v)}
			}
		} else {
			resMap, err = svc.TranslateBatch(ctx, reqItems, target)
		}

		a.post(func() {
			a.contentTrans.inFlightBatches = max(0, a.contentTrans.inFlightBatches-1)
			if errors.Is(err, context.Canceled) || gen != a.contentTrans.videoGen {
				for _, job := range jobs {
					job.tr.busy = false
					job.tr.autoTried = false
				}
				return
			}
			anyFailed := false
			for _, job := range jobs {
				job.tr.busy = false
				res, ok := resMap[job.id]
				translated := strings.TrimSpace(res.Text)
				if !ok || translated == "" {
					job.tr.failed = true
					anyFailed = true
					continue
				}
				if res.Skipped {
					job.tr.failed = false
					job.tr.show = false
					continue
				}
				job.tr.text = translated
				job.tr.target = target
				job.tr.failed = false
				job.tr.show = true
			}
			if err != nil && anyFailed && showErrToast {
				a.toast = formatContentTransError(err)
			}
			a.aiFlushCommentQueue()
		})
	}()
}

// aiCommentTransBar renders the AI batch translation bar at the top of the
// comments panel when AI Translation is enabled.
func (a *app) aiCommentTransBar(c *ui.Context, sh *sheet) {
	if !a.contentTransEnabled() || sh == nil {
		return
	}
	busy := a.contentTrans.inFlightBatches > 0
	bilingual := a.contentTransBilingual()
	modeLabel := onOff(bilingual, "显示双语", "仅显示译文")
	allLabel := onOff(busy, "正在批量翻译…", "翻译全部可见评论")

	ui.Row(c.Key("ai-comment-trans-bar")).Padding(6, cmPadX, 6, cmPadX).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconSpark).Size(13, 13).TextColor(pal.accent)
		btnAll := ui.ButtonBase(c.Key("ai-trans-all-comments")).Height(24).PaddingX(9).Radius(12).Center().
			FocusRing(false).Cursor(ui.CursorPointer).Disabled(busy).Label(tl(allLabel))
		btnAll.Background(pal.accent.Alpha(onOff[float32](btnAll.Hovered(), 0.24, 0.14)))
		btnAll.Children(func() {
			ui.Text(c, tl(allLabel)).FontSize(11.5).FontWeight(boldWeight(600)).TextColor(pal.accent).SingleLine()
		})
		if btnAll.Clicked() {
			a.aiTranslateAllVisibleComments(sh)
		}

		ui.Spacer(c)

		btnMode := ui.ButtonBase(c.Key("ai-trans-bilingual-toggle")).Height(24).PaddingX(8).Radius(12).Center().
			FocusRing(false).Cursor(ui.CursorPointer).Label(tl(modeLabel)).Tooltip(tl("切换双语显示或仅显示译文"))
		btnMode.Background(onOff(btnMode.Hovered(), pal.press, onOff(pal.dark, ui.RGBA(255, 255, 255, 0.06), ui.RGBA(17, 20, 30, 0.05))))
		btnMode.Children(func() {
			ui.Text(c, tl(modeLabel)).FontSize(11).FontWeight(500).TextColor(pal.muted).SingleLine()
		})
		if btnMode.Clicked() {
			a.setContentTransBilingual(!bilingual)
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
}

// contentCaptionTranslationBlock renders the translated video description
// directly below the original caption without overwriting s.v.Desc.
func (a *app) contentCaptionTranslationBlock(c *ui.Context, s *slot, hovered *bool) {
	if s == nil || !s.descShowTrans || !ttDiffersFromOriginal(s.v.Desc, s.descTrans) {
		return
	}
	row := ui.Row(c.Key("caption-trans:"+s.v.ID)).AlignItems(ui.Stretch).Gap(7).Margin(2, 0, 0, 0)
	if row.Hovered() && hovered != nil {
		*hovered = true
	}
	row.Children(func() {
		ui.Box(c).Width(2).Radius(1).Background(ui.RGBA(255, 255, 255, 0.58))
		el := ui.Text(c.Key("caption-trans-text:"+s.v.ID), rawStr(s.descTrans)).FontSize(13.5).
			TextColor(ui.RGBA(255, 255, 255, 0.94)).TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.55)).Selectable().Shrink(1).MinWidth(0)
		if !s.descOpen {
			el.MaxLines(2)
		}
	})
}

// profileBioReplacement returns (translated, true) when user bio translation
// is visible in translation-only mode (non-bilingual), without mutating u.Signature.
func (a *app) profileBioReplacement(u dy.User, sig string) (string, bool) {
	if !a.bioCanTranslate(sig) || a.contentTransBilingual() {
		return "", false
	}
	key := u.ID + "\x00" + sig
	target := a.contentTranslateTarget()
	tr := a.contentTrans.bio[key]
	if tr == nil || (tr.target != "" && tr.target != target) || !tr.show || !ttDiffersFromOriginal(sig, tr.text) {
		return "", false
	}
	return tr.text, true
}

// profileBioTranslateBlock renders the "See translation" / "See original" /
// "Copy translation" controls and optional translated user bio in profileHeader.
func (a *app) profileBioTranslateBlock(c *ui.Context, u dy.User, sig string) {
	if !a.bioCanTranslate(sig) {
		return
	}
	key := u.ID + "\x00" + sig
	target := a.contentTranslateTarget()
	tr := a.contentTrans.bio[key]
	if tr != nil && tr.target != "" && tr.target != target {
		tr = nil
	}
	showing := tr != nil && tr.show && ttDiffersFromOriginal(sig, tr.text)
	if showing && a.contentTransBilingual() {
		a.ttCommentTranslationBlock(c, "bio-"+u.ID, sig, tr.text, 12.5)
	}
	label := "查看翻译"
	busy := false
	if tr != nil {
		label = contentTransButtonLabel(tr.busy, tr.show, tr.failed, tr.text != "")
		busy = tr.busy
	}
	ui.Row(c.Key("bio-trans-actions:" + u.ID)).Gap(10).AlignItems(ui.Center).Children(func() {
		btn := ui.ButtonBase(c.Key("bio-trans:"+u.ID)).Padding(2, 4).Radius(5).
			FocusRing(false).Cursor(ui.CursorPointer).Disabled(busy).Label(tl(label))
		btn.Children(func() {
			t := ui.Text(c, tl(label)).FontSize(12).FontWeight(500).TextColor(onOff(btn.Hovered(), pal.accent, pal.muted)).SingleLine()
			if btn.Hovered() {
				t.Underline()
			}
		})
		if btn.Clicked() {
			a.toggleBioTranslation(key, sig)
		}
		if showing {
			cp := ui.ButtonBase(c.Key("bio-trans-copy:"+u.ID)).Row().Gap(3).Padding(2, 4).Radius(5).
				AlignItems(ui.Center).FocusRing(false).Cursor(ui.CursorPointer).Label(tl("复制译文"))
			cp.Children(func() {
				col := onOff(cp.Hovered(), pal.accent, pal.muted)
				ui.Icon(c, iconCopy).Size(11, 11).TextColor(col)
				ui.Text(c, tl("复制译文")).FontSize(11.5).TextColor(col).SingleLine()
			})
			if cp.Clicked() {
				a.copyTranslationText(tr.text)
			}
		}
	})
}

func (a *app) toggleBioTranslation(key, sig string) {
	target := a.contentTranslateTarget()
	if a.contentTrans.bio == nil {
		a.contentTrans.bio = map[string]*commentTrans{}
	}
	tr := a.contentTrans.bio[key]
	if tr != nil && tr.target != "" && tr.target != target {
		tr = nil
	}
	switch {
	case tr != nil && tr.busy:
		return
	case tr != nil && tr.text != "":
		tr.show = !tr.show
		return
	}
	if cached, ok := a.contentTranslateService().LookupCache(sig, target); ok {
		a.contentTrans.bio[key] = &commentTrans{text: cached, target: target, show: true}
		return
	}
	tr = &commentTrans{target: target, busy: true}
	a.contentTrans.bio[key] = tr
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		translated, used, err := a.contentTranslateText(ctx, sig, target)
		cancel()
		a.post(func() {
			tr.busy = false
			if !used {
				tr.failed = true
				a.toast = "请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥"
				return
			}
			if err != nil {
				tr.failed = true
				a.toast = formatContentTransError(err)
				return
			}
			tr.text = strings.TrimSpace(translated)
			tr.target, tr.failed, tr.show = target, tr.text == "", tr.text != ""
		})
	}()
}

// liveTitleDisplayAndControl renders a MyLive room title with optional inline
// AI translation (bilingual or translation-only) and copy button.
func (a *app) liveTitleDisplayAndControl(c *ui.Context, paneKey, roomKey, title string, titleCol, iconCol ui.Color) {
	target := a.contentTranslateTarget()
	fullKey := roomKey + "\x00" + title
	var tr *commentTrans
	if a.contentTrans.liveTitles != nil {
		tr = a.contentTrans.liveTitles[fullKey]
		if tr != nil && tr.target != "" && tr.target != target {
			tr = nil
		}
	}
	shown := title
	if tr != nil && tr.show && ttDiffersFromOriginal(title, tr.text) {
		if a.contentTransBilingual() {
			shown = title + " · " + tr.text
		} else {
			shown = tr.text
		}
	}
	rawText(c, shown).FontSize(11).FontWeight(500).TextColor(titleCol).
		SingleLine().Grow(1).Shrink(1).MinWidth(32)

	if !a.liveTitleCanTranslate(title) {
		return
	}
	label := "查看翻译"
	busy := false
	if tr != nil {
		label = contentTransButtonLabel(tr.busy, tr.show, tr.failed, tr.text != "")
		busy = tr.busy
	}
	btn := ui.ButtonBase(c.Key(paneKey + "-trans-title")).Height(18).PaddingX(5).Radius(5).Center().
		FocusRing(false).Cursor(ui.CursorPointer).Disabled(busy).Label(tl(label)).Tooltip(tl(label))
	if btn.Hovered() || (tr != nil && tr.show) {
		btn.Background(pal.accent.Alpha(0.18))
	}
	btn.Children(func() {
		col := onOff(tr != nil && tr.show, pal.accent, iconCol)
		ui.Text(c, tl(label)).FontSize(10).FontWeight(500).TextColor(col).SingleLine()
	})
	if btn.Clicked() {
		a.toggleLiveTitleTranslation(fullKey, title)
	}
	if tr != nil && tr.show && ttDiffersFromOriginal(title, tr.text) {
		cp := ui.ButtonBase(c.Key(paneKey+"-trans-copy")).Size(18, 18).Radius(5).Center().
			FocusRing(false).Cursor(ui.CursorPointer).Label(tl("复制译文")).Tooltip(tl("复制译文"))
		if cp.Hovered() {
			cp.Background(pal.accent.Alpha(0.18))
		}
		cp.Children(func() {
			ui.Icon(c, iconCopy).Size(10, 10).TextColor(iconCol)
		})
		if cp.Clicked() {
			a.copyTranslationText(tr.text)
		}
	}
}

func (a *app) toggleLiveTitleTranslation(fullKey, title string) {
	target := a.contentTranslateTarget()
	if a.contentTrans.liveTitles == nil {
		a.contentTrans.liveTitles = map[string]*commentTrans{}
	}
	tr := a.contentTrans.liveTitles[fullKey]
	if tr != nil && tr.target != "" && tr.target != target {
		tr = nil
	}
	switch {
	case tr != nil && tr.busy:
		return
	case tr != nil && tr.text != "":
		tr.show = !tr.show
		return
	}
	if cached, ok := a.contentTranslateService().LookupCache(title, target); ok {
		a.contentTrans.liveTitles[fullKey] = &commentTrans{text: cached, target: target, show: true}
		return
	}
	tr = &commentTrans{target: target, busy: true}
	a.contentTrans.liveTitles[fullKey] = tr
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		translated, used, err := a.contentTranslateText(ctx, title, target)
		cancel()
		a.post(func() {
			tr.busy = false
			if !used {
				tr.failed = true
				a.toast = "请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥"
				return
			}
			if err != nil {
				tr.failed = true
				a.toast = formatContentTransError(err)
				return
			}
			tr.text = strings.TrimSpace(translated)
			tr.target, tr.failed, tr.show = target, tr.text == "", tr.text != ""
		})
	}()
}

// aiTranslateSubtitleCues translates a slice of video subtitle text cues using
// OpenAI Responses API batched Structured Outputs (10–20 cues per request).
func (a *app) aiTranslateSubtitleCues(ctx context.Context, cues []string, target string) ([]string, error) {
	if len(cues) == 0 {
		return nil, nil
	}
	svc := a.contentTranslateService()
	items := make([]translate.BatchItem, len(cues))
	for i, text := range cues {
		items[i] = translate.BatchItem{ID: fmt.Sprintf("sub_%d", i), Text: text}
	}
	resMap, err := svc.TranslateBatch(ctx, items, target)
	if err != nil && len(resMap) == 0 {
		return nil, err
	}
	out := make([]string, len(cues))
	for i, orig := range cues {
		if r, ok := resMap[fmt.Sprintf("sub_%d", i)]; ok && strings.TrimSpace(r.Text) != "" {
			out[i] = strings.TrimSpace(r.Text)
		} else {
			out[i] = orig
		}
	}
	return out, nil
}

func (a *app) saveOpenAIKey() {
	key := strings.TrimSpace(a.contentTrans.apiKeyDraft)
	if key == "" {
		a.toast = "请输入 OpenAI API 密钥"
		return
	}
	ks := a.contentTransKeyStore()
	if err := ks.Save(key); err != nil {
		a.toast = "保存密钥失败：" + translate.RedactSecretError(err).Error()
		return
	}
	a.contentTrans.apiKeyDraft = "" // Clear plaintext draft from memory immediately.
	a.contentTrans.showKey = false
	a.contentTrans.testMsg = ""
	a.contentTrans.keySavedNotice = fmt.Sprintf("已安全保存到 %s", ks.BackendName())
	a.toast = "OpenAI API 密钥已安全保存到系统凭据库"
}

func (a *app) deleteOpenAIKey() {
	ks := a.contentTransKeyStore()
	if err := ks.Delete(); err != nil {
		a.toast = "清除密钥失败：" + translate.RedactSecretError(err).Error()
		return
	}
	a.contentTrans.apiKeyDraft = ""
	a.contentTrans.testMsg = ""
	a.contentTrans.keySavedNotice = ""
	a.toast = "已从系统凭据库移除 OpenAI API 密钥"
}

func (a *app) clearAITranslateCache() {
	svc := a.contentTranslateService()
	removed, err := svc.ClearCache()
	a.contentTrans.bio = nil
	a.contentTrans.liveTitles = nil
	a.ttTrans.items = nil
	a.ttTrans.lru = nil
	if a.sheet != nil {
		a.sheet.trans = nil
	}
	if err != nil {
		a.toast = "清除翻译缓存失败：" + err.Error()
		return
	}
	a.toast = fmt.Sprintf("已清除 %d 条翻译缓存", removed)
}

func (a *app) testContentTranslate() {
	if a.contentTrans.testBusy {
		return
	}
	svc := a.contentTranslateService()
	target := a.contentTranslateTarget()
	a.contentTrans.testGen++
	gen := a.contentTrans.testGen
	a.contentTrans.testBusy = true
	a.contentTrans.testOK = false
	a.contentTrans.testMsg = "正在测试连接…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res, usage, err := svc.TestConnection(ctx, target)
		cancel()
		a.post(func() {
			if a.contentTrans.testGen != gen {
				return
			}
			a.contentTrans.testBusy = false
			if err != nil {
				a.contentTrans.testOK = false
				a.contentTrans.testMsg = formatContentTransError(err)
				return
			}
			a.contentTrans.testOK = true
			if strings.TrimSpace(res) != "" {
				if usage.TotalTokens > 0 {
					a.contentTrans.testMsg = fmt.Sprintf("OpenAI 连接正常：%s（%d Token）", strings.TrimSpace(res), usage.TotalTokens)
				} else {
					a.contentTrans.testMsg = tl("翻译服务连接正常") + " (" + strings.TrimSpace(res) + ")"
				}
			} else {
				a.contentTrans.testMsg = "翻译服务连接正常"
			}
		})
	}()
}

func formatIntComma(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatUSD(v float64) string {
	if v <= 0 {
		return "$0.0000"
	}
	if v < 0.01 {
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.3f", v)
}

func (a *app) aiModelLabel() string {
	cur := a.contentTrans.cfg.EffectiveModel()
	for _, ch := range aiModelChoices {
		if strings.EqualFold(ch.id, cur) {
			return ch.label
		}
	}
	return aiCustomModelLabel
}

func (a *app) aiTargetLangLabel() string {
	cur := a.contentTranslateTarget()
	for _, ch := range aiTargetLangChoices {
		if strings.EqualFold(ch.code, cur) {
			return ch.label
		}
	}
	return aiTargetLangChoices[0].label
}

func (a *app) aiDailyLimitLabel() string {
	cur := a.contentTrans.cfg.DailyTokenLimit
	if cur == 0 {
		cur = translate.DefaultDailyTokenLimit
	}
	for _, ch := range aiDailyLimitChoices {
		if ch.limit == cur {
			return ch.label
		}
	}
	return fmt.Sprintf("%s Token / 天", formatIntComma(cur))
}

// settingsAITranslateBody renders the dedicated Settings -> AI Translation page.
func (a *app) settingsAITranslateBody(s *settingsUI) {
	c := s.c
	svc := a.contentTranslateService()
	hasKey, keySrc := svc.KeyStatus()
	ksName := a.contentTransKeyStore().BackendName()
	usage := svc.Usage()
	cacheCount := svc.CacheCount()

	// Privacy & Cost Notice card (always visible when not searching, or when enabling).
	if !s.searching() {
		ui.Column(c.Key("ai-privacy-notice")).Padding(12, 16, 12, 16).Gap(4).Radius(12).Margin(4, 0, 12, 0).
			Background(pal.accent.Alpha(onOff[float32](pal.dark, 0.12, 0.07))).
			Border(1, pal.accent.Alpha(0.32)).Children(func() {
			ui.Text(c, tl("隐私与费用提示")).FontSize(12.5).FontWeight(boldWeight(700)).TextColor(pal.strong)
			ui.Text(c, tl("启用后，仅需翻译的公开文本（视频简介、评论、回复、个人简介、直播标题与字幕文本）会发送至 OpenAI Responses API，并按您的 OpenAI 账户产生费用。")).
				FontSize(12).TextColor(pal.text)
			ui.Text(c, tl("MyDouyin 绝不发送抖音 Cookie、登录会话、账号凭据或私信内容；API 密钥仅保存在系统凭据库，未配置密钥时界面仍可完全离线使用中文或越南语。")).
				FontSize(11.5).TextColor(pal.muted)
		})
	}

	s.group("OpenAI 服务配置", func() {
		s.row("启用 AI 翻译", "使用官方 OpenAI Responses API 翻译评论、回复、视频简介、个人简介、直播标题与字幕。默认关闭", func() {
			on := a.contentTrans.cfg.Enabled
			if ui.Switch(c.Key("aiTransEnabled"), &on).Label(tl("启用 AI 翻译")).Changed() {
				if on && !a.contentTrans.cfg.ConsentAccepted {
					a.contentTrans.consentPending = true
				} else {
					a.contentTrans.consentPending = false
					a.contentTrans.cfg.Enabled = on
					a.contentTranslateService()
				}
			}
		})
		if a.contentTrans.consentPending && !a.contentTrans.cfg.Enabled {
			s.row("确认发送文本至 OpenAI 并了解费用", "请确认：仅发送您主动翻译或开启自动翻译的公开文本至 OpenAI，相关 Token 费用由您的 OpenAI 账户承担，自动翻译默认关闭。", func() {
				ui.Row(c.Key("ai-consent-btns")).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Button(c.Key("ai-consent-cancel"), tl("取消")).Clicked() {
						a.contentTrans.consentPending = false
					}
					if ui.Button(c.Key("ai-consent-confirm"), tl("同意并启用")).Clicked() {
						a.contentTrans.cfg.ConsentAccepted = true
						a.contentTrans.cfg.Enabled = true
						a.contentTrans.consentPending = false
						a.contentTranslateService()
					}
				})
			})
		}

		s.row("翻译提供商", "官方 OpenAI Responses API（结构化输出 JSON Schema，按条数批量合并请求）", func() {
			ui.Row(c.Key("ai-provider-pill")).Height(26).PaddingX(10).Radius(8).AlignItems(ui.Center).
				Background(pal.accent.Alpha(0.14)).Border(1, pal.accent.Alpha(0.35)).Children(func() {
				ui.Text(c, rawStr("OpenAI · Responses API")).FontSize(12).FontWeight(boldWeight(600)).TextColor(pal.accent).SingleLine()
			})
		})

		keyDesc := fmt.Sprintf("仅保存于 %s，绝不写入 settings.json；也支持环境变量 OPENAI_API_KEY", ksName)
		if keySrc == translate.KeySourceKeyStore {
			keyDesc = fmt.Sprintf("已从 %s 安全加载密钥（界面已遮罩，不会写入日志）", ksName)
		} else if keySrc == translate.KeySourceEnv {
			keyDesc = "已检测到环境变量 OPENAI_API_KEY，正在使用该密钥"
		} else if a.contentTrans.keySavedNotice != "" {
			keyDesc = a.contentTrans.keySavedNotice
		}
		s.row("OpenAI API 密钥", keyDesc, func() {
			ui.Row(c.Key("ai-key-controls")).Gap(6).AlignItems(ui.Center).Children(func() {
				placeholder := "sk-..."
				if hasKey {
					placeholder = "已配置（输入新密钥可更新）"
				}
				ui.Row(c.Key("ai-key-wrap")).Width(onOff[float32](uiLatin(), 210, 190)).Height(32).PaddingX(10).Gap(6).Radius(8).AlignItems(ui.Center).
					Background(pal.searchTint).Border(1, onOff(c.Focused(a.contentTrans.apiKeyBox), pal.focusBorder, pal.searchBorder)).Children(func() {
					in := ui.TextInputBase(c.Key("ai-apikey"), &a.contentTrans.apiKeyDraft).Bind(&a.contentTrans.apiKeyBox).
						Grow(1).Placeholder(tl(placeholder)).FontSize(12.5).Label(tl("OpenAI API 密钥"))
					if !a.contentTrans.showKey {
						in.Password()
					}
					if in.Submitted() {
						a.saveOpenAIKey()
					}
					toggleLbl := onOff(a.contentTrans.showKey, "隐藏", "显示")
					vb := ui.ButtonBase(c.Key("ai-key-vis")).Height(22).PaddingX(6).Radius(5).Center().FocusRing(false).Label(tl(toggleLbl))
					if vb.Hovered() || vb.FocusVisible() {
						vb.Background(pal.hover)
					}
					vb.Children(func() {
						ui.Text(c, tl(toggleLbl)).FontSize(11).TextColor(pal.muted).SingleLine()
					})
					if vb.Clicked() {
						a.contentTrans.showKey = !a.contentTrans.showKey
					}
				})
				if ui.Button(c.Key("ai-key-save"), tl("保存密钥")).Disabled(strings.TrimSpace(a.contentTrans.apiKeyDraft) == "").Clicked() {
					a.saveOpenAIKey()
				}
				if keySrc == translate.KeySourceKeyStore {
					if ui.Button(c.Key("ai-key-del"), tl("移除")).Clicked() {
						a.deleteOpenAIKey()
					}
				}
			})
		})

		s.row("选择模型", "优先推荐低成本、低延迟且中越口语翻译精准的模型", func() {
			labels := make([]string, 0, len(aiModelChoices)+1)
			for _, ch := range aiModelChoices {
				labels = append(labels, ch.label)
			}
			labels = append(labels, aiCustomModelLabel)
			cur := a.aiModelLabel()
			if trSelect(c.Key("aiTransModel"), &cur, labels).Width(onOff[float32](uiLatin(), 268, 240)).Label(tl("选择模型")).Changed() {
				if cur == aiCustomModelLabel {
					a.contentTrans.customModel = true
				} else {
					a.contentTrans.customModel = false
					for _, ch := range aiModelChoices {
						if ch.label == cur {
							a.contentTrans.cfg.Model = ch.id
							a.contentTrans.testMsg = ""
							a.contentTranslateService()
							break
						}
					}
				}
			}
		})
		if a.contentTrans.customModel || a.aiModelLabel() == aiCustomModelLabel || s.searching() {
			s.row("自定义模型 ID", "输入兼容 OpenAI Responses API 的现役模型 ID（如 gpt-5.4-nano）", func() {
				ui.Row(c.Key("ai-model-wrap")).Width(220).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).
					Background(pal.searchTint).Border(1, onOff(c.Focused(a.contentTrans.customModelBox), pal.focusBorder, pal.searchBorder)).Children(func() {
					if ui.TextInputBase(c.Key("ai-custom-model"), &a.contentTrans.cfg.Model).Bind(&a.contentTrans.customModelBox).
						Grow(1).Placeholder(rawStr("gpt-5.4-nano")).FontSize(12.5).Label(tl("自定义模型 ID")).Changed() {
						a.contentTranslateService()
					}
				})
			})
		}

		s.row("自定义代理地址（可选）", "留空直连官方 https://api.openai.com/v1/responses；若分发共享密钥版本，请指向安全后端代理", func() {
			ui.Row(c.Key("ai-ep-wrap")).Width(240).Height(32).PaddingX(10).Radius(8).AlignItems(ui.Center).
				Background(pal.searchTint).Border(1, onOff(c.Focused(a.contentTrans.endpointBox), pal.focusBorder, pal.searchBorder)).Children(func() {
				if ui.TextInputBase(c.Key("ai-endpoint"), &a.contentTrans.cfg.Endpoint).Bind(&a.contentTrans.endpointBox).
					Grow(1).Placeholder(rawStr("https://api.openai.com/v1/responses")).FontSize(12).Label(tl("自定义代理地址（可选）")).Changed() {
					a.contentTranslateService()
				}
			})
		})

		testDesc := a.contentTrans.testMsg
		if testDesc == "" {
			if hasKey || strings.TrimSpace(a.contentTrans.cfg.Endpoint) != "" {
				testDesc = "发送一条短测试句验证 API 密钥与模型连通性"
			} else {
				testDesc = "请先保存 OpenAI API 密钥或设置环境变量 OPENAI_API_KEY"
			}
		}
		s.row("测试连接", testDesc, func() {
			btnLbl := onOff(a.contentTrans.testBusy, "正在测试连接…", "测试连接")
			if ui.Button(c.Key("ai-test-conn"), tl(btnLbl)).Disabled(a.contentTrans.testBusy).Clicked() {
				a.testContentTranslate()
			}
		})
	})

	s.group("语言与自动翻译行为", func() {
		s.row("源语言", "自动识别中文、英语、日语等原文并跳过已是目标语言的内容", func() {
			ui.Text(c, tl("自动检测")).FontSize(13).FontWeight(500).TextColor(pal.muted).SingleLine()
		})
		s.row("目标语言", "AI 翻译输出的目标语言，默认自然流畅的越南语", func() {
			labels := make([]string, len(aiTargetLangChoices))
			for i, ch := range aiTargetLangChoices {
				labels[i] = ch.label
			}
			cur := a.aiTargetLangLabel()
			if trSelect(c.Key("aiTargetLang"), &cur, labels).Width(160).Label(tl("目标语言")).Changed() {
				for _, ch := range aiTargetLangChoices {
					if ch.label == cur {
						a.contentTrans.cfg.TargetLang = ch.code
						a.contentTranslateService()
						break
					}
				}
			}
		})
		s.row("自动翻译评论", "滚动评论区时仅自动批量翻译当前可见评论（默认关闭以节省费用）", func() {
			if ui.Switch(c.Key("aiAutoComments"), &a.contentTrans.cfg.AutoComments).Label(tl("自动翻译评论")).Changed() {
				a.contentTranslateService()
			}
		})
		s.row("自动翻译视频简介", "切换视频时自动翻译简介，并在切走时自动取消未完成请求（默认关闭）", func() {
			if ui.Switch(c.Key("aiAutoDesc"), &a.contentTrans.cfg.AutoDesc).Label(tl("自动翻译视频简介")).Changed() {
				a.contentTranslateService()
			}
		})
		s.row("自动翻译评论回复", "展开楼中楼回复时自动批量翻译当前可见回复（默认关闭）", func() {
			if ui.Switch(c.Key("aiAutoReplies"), &a.contentTrans.cfg.AutoReplies).Label(tl("自动翻译评论回复")).Changed() {
				a.contentTranslateService()
			}
		})
		s.row("显示双语", "开启后译文显示在原文下方；关闭后仅显示译文（不修改原始数据，可随时点「查看原文」）", func() {
			bilingual := a.contentTransBilingual()
			if ui.Switch(c.Key("aiBilingual"), &bilingual).Label(tl("显示双语")).Changed() {
				a.setContentTransBilingual(bilingual)
			}
		})
	})

	s.group("额度、统计与缓存", func() {
		s.row("每日 Token 上限", "达到上限后暂停发出新翻译请求，防止意外产生高额费用", func() {
			labels := make([]string, len(aiDailyLimitChoices))
			for i, ch := range aiDailyLimitChoices {
				labels[i] = ch.label
			}
			cur := a.aiDailyLimitLabel()
			if trSelect(c.Key("aiDailyLimit"), &cur, labels).Width(onOff[float32](uiLatin(), 220, 196)).Label(tl("每日 Token 上限")).Changed() {
				for _, ch := range aiDailyLimitChoices {
					if ch.label == cur {
						a.contentTrans.cfg.DailyTokenLimit = ch.limit
						a.contentTranslateService()
						break
					}
				}
			}
		})

		todaySummary := fmt.Sprintf("今日：%s Token（输入 %s / 缓存 %s / 输出 %s · %d 次请求）",
			formatIntComma(usage.TodayTokens),
			formatIntComma(usage.TodayInputTokens),
			formatIntComma(usage.TodayCachedTokens),
			formatIntComma(usage.TodayOutputTokens),
			usage.TodayRequests,
		)
		totalSummary := fmt.Sprintf("累计：%s Token", formatIntComma(usage.TotalTokens))
		s.row("Token 使用统计", todaySummary, func() {
			ui.Text(c, tl(totalSummary)).FontSize(12.5).FontWeight(500).TextColor(pal.muted).SingleLine()
		})

		costNote := fmt.Sprintf("今日预估 %s · 累计预估 %s（按 OpenAI 官方公开价格估算）", formatUSD(usage.TodayCostUSD), formatUSD(usage.TotalCostUSD))
		s.row("预估费用", costNote, func() {
			if ui.Button(c.Key("ai-reset-usage"), tl("重置统计")).Disabled(usage.TotalTokens == 0 && usage.TodayTokens == 0).Clicked() {
				svc.ResetUsage()
				a.toast = "已重置 Token 使用统计"
			}
		})

		cacheNote := fmt.Sprintf("本地已缓存 %d 条译文，重复内容直接读取缓存不消耗 Token", cacheCount)
		s.row("翻译缓存", cacheNote, func() {
			if ui.Button(c.Key("ai-clear-cache"), tl("清除翻译缓存")).Disabled(cacheCount == 0).Clicked() {
				a.clearAITranslateCache()
			}
		})
	})
}

func init() {
	entries := map[string]string{
		"应用语言选择":       "Application language",
		"AI 翻译":        "AI Translation",
		"内容翻译":         "Content translation",
		"重试翻译":         "Retry translation",
		"复制译文":         "Copy translation",
		"已复制译文":        "Translation copied",
		"复制译文失败：%s":    "Failed to copy translation: %s",
		"翻译全部可见评论":     "Translate visible comments",
		"正在批量翻译…":      "Translating batch…",
		"显示双语":         "Bilingual display",
		"仅显示译文":        "Translation only",
		"切换双语显示或仅显示译文": "Toggle bilingual or translation-only display",
		"隐私与费用提示":      "Privacy & cost notice",
		"启用后，仅需翻译的公开文本（视频简介、评论、回复、个人简介、直播标题与字幕文本）会发送至 OpenAI Responses API，并按您的 OpenAI 账户产生费用。": "When enabled, only public text you translate (video descriptions, comments, replies, bios, livestream titles, and text subtitles) is sent to OpenAI Responses API and billed to your OpenAI account.",
		"MyDouyin 绝不发送抖音 Cookie、登录会话、账号凭据或私信内容；API 密钥仅保存在系统凭据库，未配置密钥时界面仍可完全离线使用中文或越南语。":         "MyDouyin never sends Douyin cookies, sessions, credentials, or private messages. Your API key stays in your OS credential store, and the localized UI works fully offline without a key.",
		"OpenAI 服务配置": "OpenAI configuration",
		"启用 AI 翻译":    "Enable AI translation",
		"使用官方 OpenAI Responses API 翻译评论、回复、视频简介、个人简介、直播标题与字幕。默认关闭": "Translate comments, replies, video descriptions, bios, livestream titles, and subtitles via official OpenAI Responses API. Disabled by default",
		"确认发送文本至 OpenAI 并了解费用": "Confirm sending text to OpenAI & API cost",
		"请确认：仅发送您主动翻译或开启自动翻译的公开文本至 OpenAI，相关 Token 费用由您的 OpenAI 账户承担，自动翻译默认关闭。": "Confirm: only public text you translate is sent to OpenAI at your account's token cost. Auto-translation stays off by default.",
		"同意并启用": "Agree & enable",
		"翻译提供商": "Provider",
		"官方 OpenAI Responses API（结构化输出 JSON Schema，按条数批量合并请求）": "Official OpenAI Responses API (Structured Outputs JSON Schema, batched requests)",
		"OpenAI API 密钥": "OpenAI API Key",
		"仅保存于 %s，绝不写入 settings.json；也支持环境变量 OPENAI_API_KEY": "Saved only in %s, never in settings.json; OPENAI_API_KEY env var is also supported",
		"已从 %s 安全加载密钥（界面已遮罩，不会写入日志）":                        "API key loaded securely from %s (masked in UI, never logged)",
		"已检测到环境变量 OPENAI_API_KEY，正在使用该密钥":                   "Detected OPENAI_API_KEY environment variable",
		"已安全保存到 %s":                "Saved securely to %s",
		"已配置（输入新密钥可更新）":            "Configured (enter new key to update)",
		"保存密钥":                     "Save key",
		"请输入 OpenAI API 密钥":        "Please enter an OpenAI API key",
		"OpenAI API 密钥已安全保存到系统凭据库": "OpenAI API key saved to OS credential store",
		"已从系统凭据库移除 OpenAI API 密钥":  "OpenAI API key removed from OS credential store",
		"保存密钥失败：%s":                "Failed to save API key: %s",
		"清除密钥失败：%s":                "Failed to remove API key: %s",
		"选择模型":                     "Model",
		"优先推荐低成本、低延迟且中越口语翻译精准的模型":                            "Low-cost, low-latency models tuned for natural Chinese-Vietnamese translation",
		"gpt-5.4-nano（推荐 · 低成本高速）":                           "gpt-5.4-nano (Recommended · Fast & low cost)",
		"gpt-5.4-mini（高语境还原）":                                "gpt-5.4-mini (High nuance)",
		"gpt-5.4（高质量润色）":                                     "gpt-5.4 (Highest quality)",
		"自定义模型…":                                             "Custom model…",
		"自定义模型 ID":                                           "Custom model ID",
		"输入兼容 OpenAI Responses API 的现役模型 ID（如 gpt-5.4-nano）": "Enter an active model ID compatible with OpenAI Responses API (e.g. gpt-5.4-nano)",
		"所选 OpenAI 模型已停用或不可用，请在「设置 → AI 翻译」中切换为 gpt-5.4-nano 等现役模型": "Selected OpenAI model is deprecated or unavailable. Switch to an active model such as gpt-5.4-nano in Settings → AI Translation",
		"自定义代理地址（可选）": "Custom proxy URL (optional)",
		"留空直连官方 https://api.openai.com/v1/responses；若分发共享密钥版本，请指向安全后端代理": "Leave blank to call official https://api.openai.com/v1/responses; point to a secure backend proxy for shared-key builds",
		"测试连接": "Test connection",
		"发送一条短测试句验证 API 密钥与模型连通性":                  "Send a tiny sample phrase to verify your API key and model",
		"请先保存 OpenAI API 密钥或设置环境变量 OPENAI_API_KEY": "Save an OpenAI API key or set the OPENAI_API_KEY environment variable first",
		"正在测试连接…":                  "Testing connection…",
		"翻译服务连接正常":                 "Translation service connected",
		"OpenAI 连接正常：%s（%d Token）": "OpenAI connected: %s (%d tokens)",
		"语言与自动翻译行为":                "Languages & auto-translation",
		"源语言":                      "Source language",
		"自动识别中文、英语、日语等原文并跳过已是目标语言的内容": "Automatically detects source language and skips text already in the target language",
		"自动检测": "Auto-detect",
		"目标语言": "Target language",
		"AI 翻译输出的目标语言，默认自然流畅的越南语": "Output language for AI translation (natural Vietnamese by default)",
		"自动翻译评论": "Auto-translate comments",
		"滚动评论区时仅自动批量翻译当前可见评论（默认关闭以节省费用）": "Automatically batch-translate only visible comments while scrolling (off by default)",
		"自动翻译视频简介": "Auto-translate video descriptions",
		"切换视频时自动翻译简介，并在切走时自动取消未完成请求（默认关闭）": "Automatically translate descriptions on video switch and cancel stale requests (off by default)",
		"自动翻译评论回复": "Auto-translate comment replies",
		"展开楼中楼回复时自动批量翻译当前可见回复（默认关闭）":                "Automatically batch-translate visible replies when expanding threads (off by default)",
		"开启后译文显示在原文下方；关闭后仅显示译文（不修改原始数据，可随时点「查看原文」）": "When on, shows translations below the original; when off, shows translation only without altering original data",
		"额度、统计与缓存":    "Limits, usage & cache",
		"每日 Token 上限": "Daily token limit",
		"达到上限后暂停发出新翻译请求，防止意外产生高额费用": "Pauses new API calls once reached to prevent unexpected charges",
		"50,000 Token / 天":      "50,000 tokens / day",
		"100,000 Token / 天":     "100,000 tokens / day",
		"200,000 Token / 天（默认）": "200,000 tokens / day (default)",
		"500,000 Token / 天":     "500,000 tokens / day",
		"1,000,000 Token / 天":   "1,000,000 tokens / day",
		"%s Token / 天":          "%s tokens / day",
		"不限制":                   "Unlimited",
		"Token 使用统计":            "Token usage",
		"今日：%s Token（输入 %s / 缓存 %s / 输出 %s · %d 次请求）": "Today: %s tokens (in %s / cached %s / out %s · %d requests)",
		"累计：%s Token": "Total: %s tokens",
		"预估费用":        "Estimated cost",
		"今日预估 %s · 累计预估 %s（按 OpenAI 官方公开价格估算）": "Today %s · Total %s (estimated from OpenAI published rates)",
		"重置统计":           "Reset stats",
		"已重置 Token 使用统计": "Token usage stats reset",
		"翻译缓存":           "Translation cache",
		"本地已缓存 %d 条译文，重复内容直接读取缓存不消耗 Token": "%d cached translations stored locally; repeats reuse cache at zero token cost",
		"清除翻译缓存":       "Clear translation cache",
		"已清除 %d 条翻译缓存": "Cleared %d cached translations",
		"清除翻译缓存失败：%s":  "Failed to clear translation cache: %s",
		"请先在「设置 → AI 翻译」中启用并配置 OpenAI API 密钥":   "Enable AI Translation and configure your OpenAI API key in Settings → AI Translation first",
		"OpenAI API 密钥无效或已过期，请在「设置 → AI 翻译」中检查": "OpenAI API key was rejected (401). Please check Settings → AI Translation",
		"OpenAI 账户额度不足，请检查 OpenAI 账单与余额":        "OpenAI account quota exceeded. Please check your OpenAI billing balance",
		"OpenAI 请求频率受限，请稍后重试":                   "OpenAI rate limit reached (429). Please retry shortly",
		"已达到今日 Token 使用上限，可在「设置 → AI 翻译」中调整":    "Daily token limit reached. Adjust it in Settings → AI Translation",
		"AI 翻译请求超时，请稍后重试":                       "AI translation request timed out. Please retry",
		"网络连接异常，无法连接 OpenAI 服务":                 "Network error while contacting OpenAI",
		"自动翻译字幕":            "Auto-translate subtitles",
		"AI 翻译字幕":           "AI translated subtitles",
		"越南 · 胡志明市 (UTC+7)": "Vietnam · Ho Chi Minh City (UTC+7)",
		"越南语 (vi)":          "Vietnamese (vi)",
	}
	for zh, en := range entries {
		if _, exists := enText[zh]; !exists {
			enText[zh] = en
		}
	}
}
