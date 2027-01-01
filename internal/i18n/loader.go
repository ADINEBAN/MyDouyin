package i18n

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

//go:embed locales/vi-VN.json locales/en-US.json locales/zh-CN.json
var localeFS embed.FS

type catalogStore struct {
	vi      map[string]string
	en      map[string]string
	zh      map[string]string
	zhToKey map[string]string // canonical Chinese UI text -> semantic key
	zhToVI  map[string]string // canonical Chinese UI text -> Vietnamese text
	zhToEN  map[string]string // canonical Chinese UI text -> English text
}

var (
	storeOnce sync.Once
	storeInst *catalogStore
)

func loadStore() *catalogStore {
	storeOnce.Do(func() {
		vi, err := decodeStrictLocaleFile("locales/vi-VN.json")
		if err != nil {
			panic(fmt.Sprintf("i18n: load vi-VN.json: %v", err))
		}
		en, err := decodeStrictLocaleFile("locales/en-US.json")
		if err != nil {
			panic(fmt.Sprintf("i18n: load en-US.json: %v", err))
		}
		zh, err := decodeStrictLocaleFile("locales/zh-CN.json")
		if err != nil {
			panic(fmt.Sprintf("i18n: load zh-CN.json: %v", err))
		}

		zhToKey := make(map[string]string, len(zh))
		zhToVI := make(map[string]string, len(zh))
		zhToEN := make(map[string]string, len(zh))
		for key, zhVal := range zh {
			if zhVal == "" {
				continue
			}
			// Keep the first semantic key deterministically if multiple keys
			// happen to share identical Chinese text (prefer shorter canonical key).
			if prev, exists := zhToKey[zhVal]; !exists || len(key) < len(prev) || (len(key) == len(prev) && key < prev) {
				zhToKey[zhVal] = key
				if v := vi[key]; v != "" {
					zhToVI[zhVal] = v
				} else if v := en[key]; v != "" {
					zhToVI[zhVal] = v
				}
				if v := en[key]; v != "" {
					zhToEN[zhVal] = v
				}
			}
		}

		storeInst = &catalogStore{
			vi:      vi,
			en:      en,
			zh:      zh,
			zhToKey: zhToKey,
			zhToVI:  zhToVI,
			zhToEN:  zhToEN,
		}
	})
	return storeInst
}

// decodeStrictLocaleFile parses an embedded JSON object and rejects duplicate keys.
func decodeStrictLocaleFile(name string) (map[string]string, error) {
	raw, err := localeFS.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return ParseStrictJSON(raw)
}

// ParseStrictJSON parses a flat UTF-8 JSON object into a map[string]string,
// returning an error if any key is duplicated or the JSON is malformed.
func ParseStrictJSON(raw []byte) (map[string]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, fmt.Errorf("expected JSON object")
	}
	out := make(map[string]string, 256)
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, fmt.Errorf("expected string key, got %T", kt)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("duplicate translation key %q", key)
		}
		var val string
		if err := dec.Decode(&val); err != nil {
			return nil, fmt.Errorf("decode value for %q: %w", key, err)
		}
		out[key] = val
	}
	endTok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := endTok.(json.Delim); !ok || d != '}' {
		return nil, fmt.Errorf("expected closing brace")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data after JSON object")
	}
	return out, nil
}
