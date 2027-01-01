package i18n

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"douyin/internal/hant"
)

// Template and piecewise source-string translator for immediate-mode UI code
// whose source literals stay in canonical Simplified Chinese (preserving
// upstream logic, comparisons, and settings keys).

type tmplEntry struct {
	re    *regexp.Regexp
	probe string
	out   string
	fixed int
}

type pieceEntry struct {
	zh, out string
	re      *regexp.Regexp
}

type langEngine struct {
	once      sync.Once
	exact     map[string]string
	templates []tmplEntry
	pieces    map[rune][]pieceEntry

	mu   sync.Mutex
	seen map[string]string
}

var (
	viEngine langEngine
	enEngine langEngine

	// Match genuine Go fmt verbs (%% or %[flags/width/prec]verb) without matching
	// prose percentages followed by a space and ordinary words (e.g. "30% màn hình").
	verbRE = regexp.MustCompile(`%(?:%|(?:\[\d+\])?[-+#0]*\d*(?:\.\d+)?[vTtbcdoOqxXUeEfFgGspw])`)
)

// HasCJK reports whether s contains Chinese characters or full-width CJK punctuation.
func HasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFF65 || r >= 0x2E80 && unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// HasHan reports whether s contains any Han ideograph.
func HasHan(s string) bool {
	for _, r := range s {
		if r >= 0x2E80 && unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// ExtractFormatVerbs returns the non-escaped fmt verbs in s (excluding %%).
func ExtractFormatVerbs(s string) []string {
	matches := verbRE.FindAllString(s, -1)
	var out []string
	for _, m := range matches {
		if m != "%%" {
			out = append(out, m)
		}
	}
	return out
}

// TranslateSource translates a canonical Chinese UI string or formatted
// template string into the active language. Non-UI strings (titles, comments,
// usernames) that do not match any known catalog entry or template are returned
// unmodified.
func TranslateSource(s string) string {
	return TranslateSourceFor(Language(), s)
}

// TranslateSourceFor translates a canonical Chinese UI string into lang.
func TranslateSourceFor(lang, s string) string {
	if s == "" {
		return ""
	}
	switch NormalizeLanguage(lang) {
	case LangZH:
		return s
	case LangZHTW:
		return hant.Convert(s)
	case LangEN:
		if !HasCJK(s) {
			return s
		}
		return enEngine.translate(s, loadStore().zhToEN)
	default: // LangVI
		if !HasCJK(s) {
			return s
		}
		out := viEngine.translate(s, loadStore().zhToVI)
		if HasHan(out) {
			// Fallback to English catalog if Vietnamese entry is missing.
			if en := enEngine.translate(s, loadStore().zhToEN); !HasHan(en) {
				return en
			}
		}
		return out
	}
}

// RegisterFallbackSource adds extra runtime source mappings (for example,
// dynamic entries injected by tests or plugins) if not already present.
func (e *langEngine) compile(src map[string]string) {
	e.exact = src
	e.pieces = make(map[rune][]pieceEntry)
	e.seen = make(map[string]string, 512)

	addPiece := func(p pieceEntry) {
		_, size := utf8.DecodeRuneInString(p.zh)
		first := p.zh[:size]
		if strings.HasPrefix(p.zh, "%d") {
			first = "-0123456789"
		}
		for _, r := range first {
			e.pieces[r] = append(e.pieces[r], p)
		}
	}

	for zh, out := range src {
		if zh == "" || out == "" {
			continue
		}
		if !strings.Contains(zh, "%") {
			addPiece(pieceEntry{zh: zh, out: out})
			continue
		}
		var re strings.Builder
		re.WriteString(`(?s)^`)
		probe, fixed, verbs, last := "", 0, 0, 0
		adjacent, afterVerb := false, false
		addFixed := func(seg string) {
			re.WriteString(regexp.QuoteMeta(seg))
			fixed += len([]rune(strings.ReplaceAll(seg, " ", "")))
			if len(seg) > len(probe) {
				probe = seg
			}
		}
		for _, m := range verbRE.FindAllStringIndex(zh, -1) {
			v := zh[m[0]:m[1]]
			if afterVerb && m[0] == last && v != "%%" {
				adjacent = true
			}
			addFixed(zh[last:m[0]])
			last = m[1]
			afterVerb = v != "%%"
			if v == "%%" {
				addFixed("%")
				continue
			}
			verbs++
			if v[len(v)-1] == 'd' {
				re.WriteString(`(-?\d+)`)
			} else {
				re.WriteString(`(.*?)`)
			}
		}
		if verbs == 0 || adjacent {
			continue
		}
		addFixed(zh[last:])
		if first := verbRE.FindStringIndex(zh); (first[0] > 0 || strings.HasPrefix(zh, "%d")) && last < len(zh) {
			addPiece(pieceEntry{zh: zh, out: out, re: regexp.MustCompile(re.String())})
		}
		re.WriteString(`$`)
		e.templates = append(e.templates, tmplEntry{
			re:    regexp.MustCompile(re.String()),
			probe: probe,
			out:   out,
			fixed: fixed,
		})
	}

	slices.SortFunc(e.templates, func(a, b tmplEntry) int {
		if a.fixed != b.fixed {
			return b.fixed - a.fixed
		}
		if a.out != b.out {
			return strings.Compare(a.out, b.out)
		}
		return len(b.probe) - len(a.probe)
	})
	for _, ps := range e.pieces {
		slices.SortFunc(ps, func(a, b pieceEntry) int {
			if len(a.zh) != len(b.zh) {
				return len(b.zh) - len(a.zh)
			}
			return strings.Compare(a.zh, b.zh)
		})
	}
}

func (e *langEngine) translate(s string, src map[string]string) string {
	if out, ok := src[s]; ok && out != "" {
		return out
	}
	return e.match(s, src, 0)
}

func (e *langEngine) match(s string, src map[string]string, depth int) string {
	e.once.Do(func() { e.compile(src) })

	e.mu.Lock()
	if cached, ok := e.seen[s]; ok {
		e.mu.Unlock()
		return cached
	}
	e.mu.Unlock()

	best := s
	for _, t := range e.templates {
		if !strings.Contains(s, t.probe) {
			continue
		}
		if m := t.re.FindStringSubmatch(s); m != nil {
			cand := e.fillTemplate(t.out, m[1:], src, depth)
			if !HasHan(cand) {
				best = cand
				break
			}
			if best == s {
				best = cand
			}
		}
	}
	if HasHan(best) {
		if seg, ok := e.segment(s, src, depth); ok {
			best = seg
		}
	}

	e.mu.Lock()
	if len(e.seen) > 4096 {
		clear(e.seen)
	}
	e.seen[s] = best
	e.mu.Unlock()
	return best
}

func (e *langEngine) segment(s string, src map[string]string, depth int) (string, bool) {
	var b strings.Builder
	write := func(seg string) {
		last, _ := utf8.DecodeLastRuneInString(b.String())
		first, _ := utf8.DecodeRuneInString(seg)
		if b.Len() > 0 && isWordRune(last) && isWordRune(first) {
			b.WriteByte(' ')
		}
		b.WriteString(seg)
	}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		matched := false
		for _, p := range e.pieces[r] {
			if p.re == nil {
				if strings.HasPrefix(s[i:], p.zh) {
					write(p.out)
					i += len(p.zh)
					matched = true
					break
				}
			} else if m := p.re.FindStringSubmatch(s[i:]); m != nil {
				write(e.fillTemplate(p.out, m[1:], src, depth))
				i += len(m[0])
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if r >= 0x2E80 && unicode.Is(unicode.Han, r) {
			return s, false
		}
		b.WriteString(s[i : i+size])
		i += size
	}
	out := b.String()
	return out, !HasHan(out)
}

func (e *langEngine) fillTemplate(tmpl string, values []string, src map[string]string, depth int) string {
	next := 0
	return verbRE.ReplaceAllStringFunc(tmpl, func(v string) string {
		if v == "%%" {
			return "%"
		}
		i := next
		if strings.HasPrefix(v, "%[") {
			n, _ := strconv.Atoi(v[2:strings.IndexByte(v, ']')])
			i = n - 1
		}
		next = i + 1
		if i < 0 || i >= len(values) {
			return v
		}
		val := values[i]
		if depth < 4 && HasCJK(val) {
			if exact, ok := src[val]; ok && exact != "" {
				return exact
			}
			return e.match(val, src, depth+1)
		}
		return val
	})
}

func isWordRune(r rune) bool {
	return r < 0x2E80 && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
