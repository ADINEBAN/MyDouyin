package translate

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// MaskedText holds text with non-translatable tokens (URLs, @mentions,
// #hashtags, Douyin bracket emoji, and Unicode emoji) replaced by resilient
// placeholders so translation providers do not mangle them.
type MaskedText struct {
	Original string
	Masked   string
	Tokens   []string
}

// entityRE matches URLs, @handles, #hashtags (including Douyin #tag#), and
// Douyin bracket emoji tokens like [捂脸].
var entityRE = regexp.MustCompile(
	`https?://[^\s<>()]+` +
		`|www\.[^\s<>()]+` +
		`|@[\p{L}\p{N}_.-]{1,64}` +
		`|#[^#\s\p{P}][^#\s]{0,63}#?` +
		`|\[[^\[\]\r\n]{1,10}\]`,
)

// MaskEntities extracts URLs, @mentions, #hashtags, Douyin emoji tags, and
// Unicode emoji into placeholders (`ZXTOK0XZ`, `ZXTOK1XZ`, ...).
func MaskEntities(s string) MaskedText {
	var tokens []string
	addToken := func(tok string) string {
		id := len(tokens)
		tokens = append(tokens, tok)
		return fmt.Sprintf("ZXTOK%dXZ", id)
	}

	// Pass 1: URLs, @mentions, #hashtags, [emoji]
	step1 := entityRE.ReplaceAllStringFunc(s, addToken)

	// Pass 2: Unicode emoji clusters (pictographs, ZWJ sequences, variation
	// selectors, skin tones, regional indicator flags, keycaps).
	var b strings.Builder
	b.Grow(len(step1))
	runes := []rune(step1)
	for i := 0; i < len(runes); {
		if isEmojiStart(runes, i) {
			start := i
			i++
			for i < len(runes) && isEmojiContinuation(runes, i) {
				i++
			}
			b.WriteString(addToken(string(runes[start:i])))
			continue
		}
		b.WriteRune(runes[i])
		i++
	}

	return MaskedText{
		Original: s,
		Masked:   b.String(),
		Tokens:   tokens,
	}
}

var placeholderRE = regexp.MustCompile(`(?i)ZX\s*TOK\s*(\d+)\s*XZ`)

// Restore substitutes placeholders back to their original verbatim tokens.
func (m MaskedText) Restore(translated string) string {
	if len(m.Tokens) == 0 {
		return translated
	}
	return placeholderRE.ReplaceAllStringFunc(translated, func(match string) string {
		sub := placeholderRE.FindStringSubmatch(match)
		if len(sub) != 2 {
			return match
		}
		idx := 0
		for _, ch := range sub[1] {
			idx = idx*10 + int(ch-'0')
		}
		if idx >= 0 && idx < len(m.Tokens) {
			return m.Tokens[idx]
		}
		return match
	})
}

// PlainProse returns the translatable text with all placeholders stripped.
func (m MaskedText) PlainProse() string {
	return strings.TrimSpace(placeholderRE.ReplaceAllString(m.Masked, " "))
}

// HasTranslatableText reports whether there is at least one letter remaining
// after removing URLs, mentions, hashtags, and emoji.
func (m MaskedText) HasTranslatableText() bool {
	for _, r := range m.PlainProse() {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func isEmojiStart(runes []rune, i int) bool {
	r := runes[i]
	if isEmojiPictograph(r) || isRegionalIndicator(r) {
		return true
	}
	// Keycap emoji like 1️⃣, #️⃣, *️⃣
	if (r >= '0' && r <= '9' || r == '#' || r == '*') && i+1 < len(runes) {
		if runes[i+1] == 0x20E3 || (runes[i+1] == 0xFE0F && i+2 < len(runes) && runes[i+2] == 0x20E3) {
			return true
		}
	}
	return false
}

func isEmojiContinuation(runes []rune, i int) bool {
	r := runes[i]
	if r == 0xFE0F || r == 0xFE0E || r == 0x200D || r == 0x20E3 || (r >= 0x1F3FB && r <= 0x1F3FF) {
		return true
	}
	if isRegionalIndicator(r) && i > 0 && isRegionalIndicator(runes[i-1]) {
		return true
	}
	if i > 0 && runes[i-1] == 0x200D && (isEmojiPictograph(r) || isRegionalIndicator(r)) {
		return true
	}
	return false
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

func isEmojiPictograph(r rune) bool {
	return (r >= 0x1F300 && r <= 0x1FAFF) ||
		(r >= 0x2600 && r <= 0x27BF) ||
		(r >= 0x2300 && r <= 0x23FF) ||
		r == 0x2B50 || r == 0x2B55 || r == 0x203C || r == 0x2049 || r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299
}

// NormalizeTargetLang normalizes app language tags into provider-neutral codes:
// "vi", "en", "zh", "zh-hant".
func NormalizeTargetLang(tag string) string {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-"))) {
	case "vi", "vi-vn":
		return "vi"
	case "en", "en-us", "en-gb":
		return "en"
	case "zh", "zh-cn", "zh-hans", "zh-sg":
		return "zh"
	case "zh-tw", "zh-hk", "zh-hant":
		return "zh-hant"
	default:
		low := strings.ToLower(strings.TrimSpace(tag))
		if len(low) == 2 {
			return low
		}
		return ""
	}
}

// vietnameseUniqueRunes holds diacritic vowels/consonants distinctive to Vietnamese.
const vietnameseUniqueRunes = "ăâđêôơưĂÂĐÊÔƠƯ" +
	"áàảãạắằẳẵặấầẩẫậéèẻẽẹếềểễệíìỉĩịóòỏõọốồổỗộớờởỡợúùủũụứừửữựýỳỷỹỵ" +
	"ÁÀẢÃẠẮẰẲẴẶẤẦẨẪẬÉÈẺẼẸẾỀỂỄỆÍÌỈĨỊÓÒỎÕỌỐỒỔỖỘỚỜỞỠỢÚÙỦŨỤỨỪỬỮỰÝỲỶỸỴ"

// AlreadyInLanguage applies lightweight offline script heuristics to avoid
// translating prose that is already written in targetLang.
func AlreadyInLanguage(prose, targetLang string) bool {
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return true
	}
	target := NormalizeTargetLang(targetLang)
	var letters, han, kana, hangul, nonASCII, viMarks int
	for _, r := range prose {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana++
		case unicode.Is(unicode.Hangul, r):
			hangul++
		}
		if r > unicode.MaxASCII {
			nonASCII++
			if strings.ContainsRune(vietnameseUniqueRunes, r) {
				viMarks++
			}
		}
	}
	if letters == 0 {
		return true
	}
	switch target {
	case "zh", "zh-hant":
		return kana == 0 && hangul == 0 && han*2 > letters
	case "vi":
		// If prose has CJK/Hangul/Kana characters, it needs translation into Vietnamese.
		if han > 0 || kana > 0 || hangul > 0 {
			return false
		}
		// Distinctive Vietnamese diacritics with Latin script strongly indicate Vietnamese.
		return viMarks > 0 && viMarks*2 >= nonASCII
	case "en":
		return nonASCII == 0
	default:
		return false
	}
}
