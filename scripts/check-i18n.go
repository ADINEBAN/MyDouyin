//go:build ignore

// Command check-i18n audits MyDouyin's embedded locale JSON files and Go UI
// source files for translation completeness, key synchronization, duplicates,
// placeholder parity, UTF-8 validity, and leftover untranslated Chinese text.
//
// Usage:
//
//	go run ./scripts/check-i18n.go
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"douyin/internal/i18n"
)

func main() {
	locales := []string{"vi-VN", "en-US", "zh-CN"}
	catalogs := make(map[string]map[string]string, len(locales))
	errorsCount := 0

	for _, loc := range locales {
		path := filepath.Join("internal", "i18n", "locales", loc+".json")
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[FAIL] cannot read %s: %v\n", path, err)
			os.Exit(1)
		}
		if !utf8.Valid(raw) {
			fmt.Fprintf(os.Stderr, "[FAIL] %s is not valid UTF-8\n", path)
			errorsCount++
		}
		m, err := i18n.ParseStrictJSON(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[FAIL] %s invalid JSON or duplicate key: %v\n", path, err)
			os.Exit(1)
		}
		catalogs[loc] = m
		fmt.Printf("[OK] Loaded %-8s: %d keys\n", loc, len(m))
	}

	zh := catalogs["zh-CN"]
	vi := catalogs["vi-VN"]
	en := catalogs["en-US"]

	// 1. Key parity & empty check
	var missingVI, missingEN, extraVI, extraEN, emptyKeys, verbMismatch, leftoverHan []string
	for k, zhVal := range zh {
		viVal, okVI := vi[k]
		enVal, okEN := en[k]
		if !okVI {
			missingVI = append(missingVI, k)
		} else if strings.TrimSpace(viVal) == "" {
			emptyKeys = append(emptyKeys, "vi-VN:"+k)
		}
		if !okEN {
			missingEN = append(missingEN, k)
		} else if strings.TrimSpace(enVal) == "" {
			emptyKeys = append(emptyKeys, "en-US:"+k)
		}
		if strings.TrimSpace(zhVal) == "" {
			emptyKeys = append(emptyKeys, "zh-CN:"+k)
		}
		if okVI {
			if !verbsMatch(i18n.ExtractFormatVerbs(zhVal), i18n.ExtractFormatVerbs(viVal)) {
				verbMismatch = append(verbMismatch, fmt.Sprintf("vi-VN %s: zh=%v vi=%v", k, i18n.ExtractFormatVerbs(zhVal), i18n.ExtractFormatVerbs(viVal)))
			}
			if i18n.HasHan(viVal) && !allowHan(viVal) {
				leftoverHan = append(leftoverHan, fmt.Sprintf("%s = %q", k, viVal))
			}
		}
		if okEN {
			if !verbsMatch(i18n.ExtractFormatVerbs(zhVal), i18n.ExtractFormatVerbs(enVal)) {
				verbMismatch = append(verbMismatch, fmt.Sprintf("en-US %s: zh=%v en=%v", k, i18n.ExtractFormatVerbs(zhVal), i18n.ExtractFormatVerbs(enVal)))
			}
		}
	}
	for k := range vi {
		if _, ok := zh[k]; !ok {
			extraVI = append(extraVI, k)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			extraEN = append(extraEN, k)
		}
	}

	reportList := func(label string, items []string) {
		if len(items) == 0 {
			fmt.Printf("[OK] %s: 0\n", label)
			return
		}
		errorsCount += len(items)
		slices.Sort(items)
		fmt.Printf("[FAIL] %s: %d\n", label, len(items))
		for i, item := range items {
			if i >= 20 {
				fmt.Printf("  ... and %d more\n", len(items)-20)
				break
			}
			fmt.Printf("  - %s\n", item)
		}
	}

	reportList("Missing keys in vi-VN", missingVI)
	reportList("Missing keys in en-US", missingEN)
	reportList("Extra keys in vi-VN", extraVI)
	reportList("Extra keys in en-US", extraEN)
	reportList("Empty values", emptyKeys)
	reportList("Format placeholder mismatches", verbMismatch)
	reportList("Leftover Han characters in vi-VN", leftoverHan)

	// 2. Scan internal/app/*.go for Chinese UI literals missing from zh-CN.json
	zhSet := make(map[string]bool, len(zh))
	for _, v := range zh {
		zhSet[v] = true
	}
	missingSource := scanAppMissing(zhSet)
	reportList("App UI Chinese strings missing from locales", missingSource)

	if errorsCount > 0 {
		fmt.Fprintf(os.Stderr, "\ni18n audit FAILED with %d issue(s).\n", errorsCount)
		os.Exit(1)
	}
	fmt.Printf("\ni18n audit PASSED: %d keys 100%% synced across vi-VN, en-US, zh-CN.\n", len(zh))
}

func verbsMatch(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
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

func allowHan(s string) bool {
	for _, tok := range []string{"简体中文", "繁體中文", "中文", "繁体", "简体", "霞鹜文楷", "苹方-简", "苹方", "微软雅黑", "思源黑体"} {
		s = strings.ReplaceAll(s, tok, "")
	}
	return !i18n.HasHan(s)
}

func scanAppMissing(zhSet map[string]bool) []string {
	files, err := filepath.Glob(filepath.Join("internal", "app", "*.go"))
	if err != nil {
		return []string{err.Error()}
	}
	fset := token.NewFileSet()
	seen := map[string]bool{}
	var missing []string
	for _, path := range files {
		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") || strings.HasPrefix(base, "i18n") || strings.HasSuffix(base, "_i18n.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || id.Name != "tl" || len(call.Args) != 1 {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil || !i18n.HasHan(s) || zhSet[s] || seen[s] {
				return true
			}
			// Check if i18n.TranslateSource already resolves it cleanly via templates/pieces
			if tr := i18n.TranslateSourceFor(i18n.LangVI, s); !i18n.HasHan(tr) {
				return true
			}
			seen[s] = true
			pos := fset.Position(lit.Pos())
			missing = append(missing, fmt.Sprintf("%s:%d %q", filepath.Base(pos.Filename), pos.Line, s))
			return true
		})
	}
	return missing
}
