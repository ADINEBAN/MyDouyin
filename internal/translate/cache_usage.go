package translate

import (
	"container/list"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"douyin/internal/atomicfile"
)

// KeyStore stores and retrieves the user's personal OpenAI API key via the
// operating system's native secret store (Windows Credential Manager, macOS
// Keychain, or sealed file on Linux). Plaintext keys are never written into
// settings.json.
type KeyStore interface {
	BackendName() string
	Load() (string, error)
	Save(secret string) error
	Delete() error
}

// KeySource identifies where the active OpenAI API key came from.
type KeySource string

const (
	KeySourceNone     KeySource = ""
	KeySourceKeyStore KeySource = "keystore"
	KeySourceEnv      KeySource = "env"
)

// ResolveAPIKey reads the user's OpenAI API key from ks first, falling back to
// the OPENAI_API_KEY environment variable. Returns ("", KeySourceNone) when
// neither is configured.
func ResolveAPIKey(ks KeyStore) (string, KeySource) {
	if ks != nil {
		if k, err := ks.Load(); err == nil && strings.TrimSpace(k) != "" {
			return strings.TrimSpace(k), KeySourceKeyStore
		}
	}
	if k := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); k != "" {
		return k, KeySourceEnv
	}
	return "", KeySourceNone
}

// UsageSnapshot holds daily and cumulative token usage and estimated USD cost.
type UsageSnapshot struct {
	Day               string  `json:"day"`
	TodayInputTokens  int64   `json:"todayInputTokens"`
	TodayCachedTokens int64   `json:"todayCachedTokens"`
	TodayOutputTokens int64   `json:"todayOutputTokens"`
	TodayTokens       int64   `json:"todayTokens"`
	TodayRequests     int64   `json:"todayRequests"`
	TodayCostUSD      float64 `json:"todayCostUSD"`
	TotalInputTokens  int64   `json:"totalInputTokens"`
	TotalCachedTokens int64   `json:"totalCachedTokens"`
	TotalOutputTokens int64   `json:"totalOutputTokens"`
	TotalTokens       int64   `json:"totalTokens"`
	TotalRequests     int64   `json:"totalRequests"`
	TotalCostUSD      float64 `json:"totalCostUSD"`
}

func (u *UsageSnapshot) rollDay(now time.Time) bool {
	today := now.Format("2006-01-02")
	if u.Day == today {
		return false
	}
	u.Day = today
	u.TodayInputTokens = 0
	u.TodayCachedTokens = 0
	u.TodayOutputTokens = 0
	u.TodayTokens = 0
	u.TodayRequests = 0
	u.TodayCostUSD = 0
	return true
}

type usageTracker struct {
	mu   sync.Mutex
	path string
	snap UsageSnapshot
	now  func() time.Time
}

func newUsageTracker(path string) *usageTracker {
	t := &usageTracker{path: path, now: time.Now}
	t.load()
	return t
}

func (t *usageTracker) load() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.path != "" {
		if raw, err := os.ReadFile(t.path); err == nil {
			_ = json.Unmarshal(raw, &t.snap)
		}
	}
	t.snap.rollDay(t.now())
}

func (t *usageTracker) snapshot() UsageSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snap.rollDay(t.now())
	return t.snap
}

func (t *usageTracker) checkLimit(dailyLimit int64) error {
	if dailyLimit <= 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snap.rollDay(t.now())
	if t.snap.TodayTokens >= dailyLimit {
		return ErrDailyLimitReached
	}
	return nil
}

func (t *usageTracker) record(model string, delta UsageDelta) {
	if delta.TotalTokens <= 0 && delta.InputTokens <= 0 && delta.OutputTokens <= 0 {
		return
	}
	total := delta.TotalTokens
	if total == 0 {
		total = delta.InputTokens + delta.OutputTokens
	}
	cost := EstimateCostUSD(model, delta.InputTokens, delta.CachedInputTokens, delta.OutputTokens)

	t.mu.Lock()
	t.snap.rollDay(t.now())
	t.snap.TodayInputTokens += delta.InputTokens
	t.snap.TodayCachedTokens += delta.CachedInputTokens
	t.snap.TodayOutputTokens += delta.OutputTokens
	t.snap.TodayTokens += total
	t.snap.TodayRequests++
	t.snap.TodayCostUSD += cost
	t.snap.TotalInputTokens += delta.InputTokens
	t.snap.TotalCachedTokens += delta.CachedInputTokens
	t.snap.TotalOutputTokens += delta.OutputTokens
	t.snap.TotalTokens += total
	t.snap.TotalRequests++
	t.snap.TotalCostUSD += cost
	path := t.path
	snapCopy := t.snap
	t.mu.Unlock()

	if path != "" {
		if b, err := json.MarshalIndent(snapCopy, "", "  "); err == nil {
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = atomicfile.Write(path, b, 0o600)
		}
	}
}

func (t *usageTracker) reset() {
	t.mu.Lock()
	t.snap = UsageSnapshot{Day: t.now().Format("2006-01-02")}
	path := t.path
	t.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

// ---------- Persistent Disk-Backed LRU Translation Cache ----------

type cacheKey struct {
	Provider ProviderKind `json:"p"`
	Model    string       `json:"m"`
	Target   string       `json:"t"`
	Text     string       `json:"s"`
}

type cacheEntry struct {
	Key   cacheKey `json:"k"`
	Value string   `json:"v"`
}

type diskCachePayload struct {
	Version int          `json:"version"`
	Entries []cacheEntry `json:"entries"`
}

const defaultCacheCap = 8192

type persistentCache struct {
	mu       sync.Mutex
	path     string
	cap      int
	items    map[cacheKey]*list.Element
	lru      *list.List
	dirty    bool
	saveWait *time.Timer
}

func newPersistentCache(path string, cap int) *persistentCache {
	if cap <= 0 {
		cap = defaultCacheCap
	}
	c := &persistentCache{
		path:  path,
		cap:   cap,
		items: make(map[cacheKey]*list.Element, 128),
		lru:   list.New(),
	}
	c.load()
	return c
}

func (c *persistentCache) load() {
	if c.path == "" {
		return
	}
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	var payload diskCachePayload
	if json.Unmarshal(raw, &payload) != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Entries are stored newest-first; push to back to preserve LRU order.
	for _, e := range payload.Entries {
		if e.Key.Text == "" || e.Value == "" {
			continue
		}
		if _, dup := c.items[e.Key]; dup {
			continue
		}
		if c.lru.Len() >= c.cap {
			break
		}
		c.items[e.Key] = c.lru.PushBack(e)
	}
}

func (c *persistentCache) get(k cacheKey) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[k]; ok {
		c.lru.MoveToFront(el)
		return el.Value.(cacheEntry).Value, true
	}
	return "", false
}

func (c *persistentCache) put(k cacheKey, val string) {
	val = strings.TrimSpace(val)
	if k.Text == "" || val == "" {
		return
	}
	c.mu.Lock()
	if el, ok := c.items[k]; ok {
		el.Value = cacheEntry{Key: k, Value: val}
		c.lru.MoveToFront(el)
	} else {
		c.items[k] = c.lru.PushFront(cacheEntry{Key: k, Value: val})
		for c.lru.Len() > c.cap {
			oldest := c.lru.Back()
			if oldest == nil {
				break
			}
			delete(c.items, oldest.Value.(cacheEntry).Key)
			c.lru.Remove(oldest)
		}
	}
	c.dirty = true
	if c.path != "" && c.saveWait == nil {
		c.saveWait = time.AfterFunc(2*time.Second, func() { _ = c.Flush() })
	}
	c.mu.Unlock()
}

func (c *persistentCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lru.Len()
}

// Flush writes pending cache updates to disk atomically.
func (c *persistentCache) Flush() error {
	c.mu.Lock()
	if c.saveWait != nil {
		c.saveWait.Stop()
		c.saveWait = nil
	}
	if !c.dirty || c.path == "" {
		c.mu.Unlock()
		return nil
	}
	entries := make([]cacheEntry, 0, c.lru.Len())
	for el := c.lru.Front(); el != nil; el = el.Next() {
		entries = append(entries, el.Value.(cacheEntry))
	}
	c.dirty = false
	path := c.path
	c.mu.Unlock()

	raw, err := json.Marshal(diskCachePayload{Version: 1, Entries: entries})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicfile.Write(path, raw, 0o600)
}

// Clear empties both in-memory and on-disk caches, returning the count removed.
func (c *persistentCache) Clear() (int, error) {
	c.mu.Lock()
	if c.saveWait != nil {
		c.saveWait.Stop()
		c.saveWait = nil
	}
	removed := c.lru.Len()
	clear(c.items)
	c.lru.Init()
	c.dirty = false
	path := c.path
	c.mu.Unlock()

	if path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
	}
	return removed, nil
}
