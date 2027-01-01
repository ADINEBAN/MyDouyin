package i18n

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FormatCount formats a non-negative integer count according to the active
// locale's compact number conventions without mutating underlying API values.
//
// Examples:
//   - vi-VN: 999 -> "999", 10000 -> "10 N", 100000 -> "100 N", 1000000 -> "1 Tr", 100000000 -> "100 Tr", 1200000000 -> "1,2 Tỷ"
//   - en-US: 999 -> "999", 12345 -> "12.3K", 1000000 -> "1M", 1200000000 -> "1.2B"
//   - zh-CN: 999 -> "999", 10000 -> "1.0万", 100000000 -> "1.0亿"
//   - zh-Hant: 999 -> "999", 10000 -> "1.0萬", 100000000 -> "1.0億"
func FormatCount(n int64) string {
	return FormatCountFor(Language(), n)
}

// FormatCountFor formats n for a specific language code.
func FormatCountFor(lang string, n int64) string {
	if n < 0 {
		n = 0
	}
	switch NormalizeLanguage(lang) {
	case LangVI:
		return formatCountVI(n)
	case LangEN:
		return formatCountEN(n)
	case LangZHTW:
		if n >= 100_000_000 {
			return fmt.Sprintf("%.1f億", float64(n)/1e8)
		}
		if n >= 10_000 {
			return fmt.Sprintf("%.1f萬", float64(n)/1e4)
		}
		return strconv.FormatInt(n, 10)
	default: // LangZH
		if n >= 100_000_000 {
			return fmt.Sprintf("%.1f亿", float64(n)/1e8)
		}
		if n >= 10_000 {
			return fmt.Sprintf("%.1f万", float64(n)/1e4)
		}
		return strconv.FormatInt(n, 10)
	}
}

func formatCountEN(n int64) string {
	for _, u := range []struct {
		at  float64
		suf string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if f := float64(n); f >= u.at {
			return strings.TrimSuffix(strconv.FormatFloat(f/u.at, 'f', 1, 64), ".0") + u.suf
		}
	}
	return strconv.FormatInt(n, 10)
}

func formatCountVI(n int64) string {
	for _, u := range []struct {
		at  float64
		suf string
	}{{1e9, " Tỷ"}, {1e6, " Tr"}, {1e3, " N"}} {
		if f := float64(n); f >= u.at {
			v := strings.TrimSuffix(strconv.FormatFloat(f/u.at, 'f', 1, 64), ".0")
			v = strings.ReplaceAll(v, ".", ",")
			return v + u.suf
		}
	}
	return strconv.FormatInt(n, 10)
}

// FormatWordCount formats a novel/text character count for the active locale.
func FormatWordCount(n int64) string {
	return FormatWordCountFor(Language(), n)
}

// FormatWordCountFor formats a character count for lang.
func FormatWordCountFor(lang string, n int64) string {
	if n <= 0 {
		return ""
	}
	switch NormalizeLanguage(lang) {
	case LangVI:
		return formatCountVI(n) + " chữ"
	case LangEN:
		return formatCountEN(n) + " chars"
	case LangZHTW:
		if n >= 100_000_000 {
			s := strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.2f", float64(n)/1e8), "0"), ".")
			return s + " 億字"
		}
		if n >= 10_000 {
			s := strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1e4), ".0")
			return s + " 萬字"
		}
		return fmt.Sprintf("%d 字", n)
	default:
		if n >= 100_000_000 {
			s := strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.2f", float64(n)/1e8), "0"), ".")
			return s + " 亿字"
		}
		if n >= 10_000 {
			s := strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1e4), ".0")
			return s + " 万字"
		}
		return fmt.Sprintf("%d 字", n)
	}
}

// FormatDate formats t as a calendar date in the active locale.
// Vietnamese uses dd/MM/yyyy.
func FormatDate(t time.Time) string {
	return FormatDateFor(Language(), t)
}

// FormatDateFor formats t as a calendar date for lang.
func FormatDateFor(lang string, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	switch NormalizeLanguage(lang) {
	case LangVI:
		return t.Format("02/01/2006")
	case LangEN:
		return t.Format("Jan 2, 2006")
	default:
		return fmt.Sprintf("%d年%d月%d日", t.Year(), t.Month(), t.Day())
	}
}

// FormatTime formats t as HH:mm (or HH:mm:ss when withSeconds is true).
func FormatTime(t time.Time, withSeconds bool) string {
	if t.IsZero() {
		return ""
	}
	if withSeconds {
		return t.Format("15:04:05")
	}
	return t.Format("15:04")
}

// FormatStageClock formats the video stage clock overlay according to the
// active locale's date convention (dd/MM/yyyy in vi-VN, YYYY-MM-DD in others).
func FormatStageClock(now time.Time, showDate, hideYear, showSeconds bool) string {
	return FormatStageClockFor(Language(), now, showDate, hideYear, showSeconds)
}

// FormatStageClockFor formats the stage clock for lang.
func FormatStageClockFor(lang string, now time.Time, showDate, hideYear, showSeconds bool) string {
	if NormalizeLanguage(lang) == LangVI {
		switch {
		case showDate && hideYear && showSeconds:
			return now.Format("02/01 15:04:05")
		case showDate && hideYear:
			return now.Format("02/01 15:04")
		case showDate && showSeconds:
			return now.Format("02/01/2006 15:04:05")
		case showDate:
			return now.Format("02/01/2006 15:04")
		case showSeconds:
			return now.Format("15:04:05")
		default:
			return now.Format("15:04")
		}
	}
	switch {
	case showDate && hideYear && showSeconds:
		return now.Format("01-02 15:04:05")
	case showDate && hideYear:
		return now.Format("01-02 15:04")
	case showDate && showSeconds:
		return now.Format("2006-01-02 15:04:05")
	case showDate:
		return now.Format("2006-01-02 15:04")
	case showSeconds:
		return now.Format("15:04:05")
	default:
		return now.Format("15:04")
	}
}

// FormatRelativeTime formats t relative to now in the active locale.
//
// Vietnamese examples:
//   - < 1 min: "Vừa xong"
//   - 5 min:   "5 phút trước"
//   - 2 h:     "2 giờ trước"
//   - 1 day:   "Hôm qua"
//   - 3 days:  "3 ngày trước"
//   - 7-13 d:  "1 tuần trước"
//   - older:   "dd/MM/yyyy" (or "dd/MM" if within the same year? Wait: dd/MM/yyyy per spec)
func FormatRelativeTime(t, now time.Time) string {
	return FormatRelativeTimeFor(Language(), t, now)
}

// FormatRelativeTimeFor formats t relative to now for lang.
func FormatRelativeTimeFor(lang string, t, now time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch NormalizeLanguage(lang) {
	case LangVI:
		switch {
		case d < time.Minute:
			return "Vừa xong"
		case d < time.Hour:
			return fmt.Sprintf("%d phút trước", int(d.Minutes()))
		case d < 24*time.Hour:
			return fmt.Sprintf("%d giờ trước", int(d.Hours()))
		case d < 48*time.Hour:
			return "Hôm qua"
		case d < 7*24*time.Hour:
			return fmt.Sprintf("%d ngày trước", int(d.Hours()/24))
		case d < 14*24*time.Hour:
			return "1 tuần trước"
		default:
			return t.Format("02/01/2006")
		}
	case LangEN:
		switch {
		case d < time.Hour:
			return strconv.Itoa(max(1, int(d.Minutes()))) + " min ago"
		case d < 24*time.Hour:
			return strconv.Itoa(int(d.Hours())) + " h ago"
		case d < 48*time.Hour:
			return "1 day ago"
		case d < 7*24*time.Hour:
			return strconv.Itoa(int(d.Hours()/24)) + " days ago"
		case t.Year() == now.Year():
			return t.Format("Jan 2")
		default:
			return t.Format("Jan 2, 2006")
		}
	case LangZHTW:
		switch {
		case d < time.Hour:
			return fmt.Sprintf("%d分鐘前", max(1, int(d.Minutes())))
		case d < 24*time.Hour:
			return fmt.Sprintf("%d小時前", int(d.Hours()))
		case d < 7*24*time.Hour:
			return fmt.Sprintf("%d天前", int(d.Hours()/24))
		case t.Year() == now.Year():
			return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
		default:
			return fmt.Sprintf("%d年%d月%d日", t.Year(), t.Month(), t.Day())
		}
	default: // LangZH
		switch {
		case d < time.Hour:
			return fmt.Sprintf("%d分钟前", max(1, int(d.Minutes())))
		case d < 24*time.Hour:
			return fmt.Sprintf("%d小时前", int(d.Hours()))
		case d < 7*24*time.Hour:
			return fmt.Sprintf("%d天前", int(d.Hours()/24))
		case t.Year() == now.Year():
			return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
		default:
			return fmt.Sprintf("%d年%d月%d日", t.Year(), t.Month(), t.Day())
		}
	}
}
