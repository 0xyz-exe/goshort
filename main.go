package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

const (
	maxURLLength = 2048
	maxBodySize  = 4096
)

var codePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)
var reserved = map[string]bool{"api": true, "healthz": true, "readyz": true, "s": true, "assets": true, "favicon.ico": true}

type config struct {
	addr, baseURL, dbPath string
	cacheTTL              time.Duration
	cacheMax              int
	ratePerMinute         int
}

func loadConfig() (config, error) {
	port := env("APP_PORT", "8080")
	c := config{
		addr:          env("APP_HOST", "127.0.0.1") + ":" + port,
		baseURL:       strings.TrimRight(env("APP_BASE_URL", "http://localhost:"+port), "/"),
		dbPath:        env("DATABASE_PATH", "./data/goshort.db"),
		cacheTTL:      5 * time.Minute,
		cacheMax:      10000,
		ratePerMinute: 30,
	}
	if parsed, err := time.ParseDuration(env("CACHE_TTL", "5m")); err != nil || parsed <= 0 {
		return c, errors.New("CACHE_TTL must be a positive duration")
	} else {
		c.cacheTTL = parsed
	}
	if n, err := fmt.Sscan(env("CACHE_MAX_ENTRIES", "10000"), &c.cacheMax); err != nil || n != 1 || c.cacheMax < 1 {
		return c, errors.New("CACHE_MAX_ENTRIES must be a positive integer")
	}
	if n, err := fmt.Sscan(env("RATE_LIMIT_PER_MINUTE", "30"), &c.ratePerMinute); err != nil || n != 1 || c.ratePerMinute < 1 {
		return c, errors.New("RATE_LIMIT_PER_MINUTE must be a positive integer")
	}
	u, err := url.Parse(c.baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return c, errors.New("APP_BASE_URL must be an absolute HTTP(S) URL without credentials")
	}
	if c.dbPath == "" {
		return c, errors.New("DATABASE_PATH cannot be empty")
	}
	return c, nil
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

type link struct {
	Code        string  `json:"code"`
	OriginalURL string  `json:"original_url"`
	CreatedAt   string  `json:"created_at"`
	ExpiresAt   *string `json:"expires_at"`
	ClickCount  int64   `json:"click_count"`
	Active      bool    `json:"active"`
}

type cacheItem struct {
	url     string
	expires time.Time
}
type linkCache struct {
	mu      sync.Mutex
	items   map[string]cacheItem
	max     int
	hits    uint64
	misses  uint64
	closed  chan struct{}
	stopped sync.Once
}

func newCache(max int) *linkCache {
	return &linkCache{items: make(map[string]cacheItem), max: max, closed: make(chan struct{})}
}
func (c *linkCache) get(code string, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[code]
	if !ok || !item.expires.After(now) {
		delete(c.items, code)
		c.misses++
		return "", false
	}
	c.hits++
	return item.url, true
}
func (c *linkCache) put(code, target string, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= c.max {
		for key, item := range c.items {
			if !item.expires.After(time.Now()) {
				delete(c.items, key)
			}
		}
		if len(c.items) >= c.max {
			for key := range c.items {
				delete(c.items, key)
				break
			}
		}
	}
	c.items[code] = cacheItem{url: target, expires: until}
}
func (c *linkCache) invalidate(code string) {
	c.mu.Lock()
	delete(c.items, code)
	c.mu.Unlock()
}
func (c *linkCache) runCleanup(interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			c.mu.Lock()
			for key, item := range c.items {
				if !item.expires.After(time.Now()) {
					delete(c.items, key)
				}
			}
			c.mu.Unlock()
		case <-c.closed:
			return
		}
	}
}
func (c *linkCache) close() { c.stopped.Do(func() { close(c.closed) }) }

type application struct {
	db        *sql.DB
	cache     *linkCache
	cacheTTL  time.Duration
	stateMu   sync.RWMutex
	baseURL   string
	logger    *slog.Logger
	rateMu    sync.Mutex
	rate      map[string]bucket
	rateLimit int
}
type bucket struct {
	start time.Time
	count int
}

func (a *application) allow(key string, now time.Time) bool {
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	b := a.rate[key]
	if now.Sub(b.start) >= time.Minute || b.start.IsZero() {
		b = bucket{start: now}
	}
	if b.count >= a.rateLimit {
		a.rate[key] = b
		return false
	}
	b.count++
	a.rate[key] = b
	if len(a.rate) > 10000 {
		for k, v := range a.rate {
			if now.Sub(v.start) >= time.Minute {
				delete(a.rate, k)
			}
		}
	}
	return true
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--healthcheck" {
		client := http.Client{Timeout: time.Second}
		resp, err := client.Get("http://127.0.0.1:" + env("APP_PORT", "8080") + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		_ = resp.Body.Close()
		return
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := loadConfig()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.dbPath), 0755); err != nil {
		logger.Error("create database directory", "error", err)
		os.Exit(1)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(cfg.dbPath)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		logger.Error("connect database", "error", err)
		os.Exit(1)
	}
	migration, err := staticFiles.ReadFile("migrations/001_init.sql")
	if err != nil {
		logger.Error("read database migration", "error", err)
		os.Exit(1)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		logger.Error("migrate database", "error", err)
		os.Exit(1)
	}
	app := &application{db: db, cache: newCache(cfg.cacheMax), cacheTTL: cfg.cacheTTL, baseURL: cfg.baseURL, logger: logger, rate: make(map[string]bucket), rateLimit: cfg.ratePerMinute}
	go app.cache.runCleanup(time.Minute)
	server := &http.Server{Addr: cfg.addr, Handler: app.routes(), ReadTimeout: 5 * time.Second, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		app.cache.close()
		_ = db.Close()
	}()
	logger.Info("GoShort listening", "addr", cfg.addr, "base_url", cfg.baseURL)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server failed", "error", err)
		os.Exit(1)
	}
}

//go:embed web/static/* migrations/*.sql
var staticFiles embed.FS

var page = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="dark light"><meta name="description" content="A fast, simple, privacy-minded URL shortener."><title>GoShort — Shorten links. Simplify sharing.</title><link rel="stylesheet" href="/assets/style.css"></head>
<body><a class="skip" href="#main">Skip to content</a><header><a class="brand" href="/"><span class="brandmark" aria-hidden="true">G</span> GoShort</a><nav class="header-actions"><button id="theme-toggle" class="theme-toggle" type="button" aria-label="Switch to light theme">Light theme</button><a class="github" href="https://github.com/0xyz-exe/goshort" rel="noreferrer">GitHub ↗</a></nav></header><main id="main" tabindex="-1"><section class="hero"><p class="eyebrow"><span></span> SIMPLE LINKS. MORE SIGNAL.</p><h1>Shorten links.<br><em>Simplify sharing.</em></h1><p class="intro">A little less URL. A lot more room for what matters.</p><form id="shorten"><label for="url">Your long URL</label><div class="field"><span>↗</span><input id="url" name="url" type="url" maxlength="2048" placeholder="https://example.com/your-very-long-link" required autocomplete="url"></div><div class="options"><div><label for="alias">Custom alias <small>optional</small></label><div class="field alias"><span>/s/</span><input id="alias" name="custom_alias" maxlength="32" pattern="[A-Za-z0-9_-]{3,32}" placeholder="my-link"></div></div><div><label for="expires">Link expires <small>optional</small></label><div class="field"><input id="expires" name="expires_at" type="datetime-local"></div></div></div><div class="form-actions"><button id="submit" type="submit">Shorten URL <b>↗</b></button><button id="clear" type="reset" class="clear-form">Clear form</button></div><p class="hint">Free to use. No account required. Keep your management token safe.</p></form><div id="result" class="result" hidden aria-live="polite"></div><p id="status" class="status" role="status" aria-live="polite"></p></section><section class="how"><div><span class="number">01</span><h2>Drop in a link</h2><p>Paste any valid HTTP or HTTPS destination.</p></div><div><span class="number">02</span><h2>Make it yours</h2><p>Choose a memorable alias or let us create one.</p></div><div><span class="number">03</span><h2>Share away</h2><p>Copy your short link. Your original stays private.</p></div></section></main><footer><span>© GoShort · Built with Go, thoughtfully.</span><a href="/healthz">System status ↗</a></footer><script src="/assets/app.js" defer></script></body></html>`))

func (a *application) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, nil)
	})
	assets, err := fs.Sub(staticFiles, "web/static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assets))))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]any{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("GET /api/v1/stats", a.stats)
	mux.HandleFunc("POST /api/v1/links", a.create)
	mux.HandleFunc("GET /api/v1/links/{code}", a.getLink)
	mux.HandleFunc("GET /api/v1/links/{code}/stats", a.getStats)
	mux.HandleFunc("PATCH /api/v1/links/{code}", a.update)
	mux.HandleFunc("DELETE /api/v1/links/{code}", a.delete)
	mux.HandleFunc("GET /s/{code}", a.redirect)
	return securityHeaders(a.recoverer(a.accessLog(mux)))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}
func (a *application) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				a.logger.Error("request panic recovered", "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
func (a *application) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		a.logger.Info("http request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds())
	})
}
func (a *application) ready(w http.ResponseWriter, r *http.Request) {
	if err := a.db.PingContext(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "NOT_READY", "Service is temporarily unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}
func (a *application) stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, 405, "METHOD_NOT_ALLOWED", "Method not allowed.")
		return
	}
	var links, clicks int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT COUNT(*), COALESCE(SUM(click_count),0) FROM links WHERE is_active=1").Scan(&links, &clicks); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Unable to load statistics.")
		return
	}
	writeJSON(w, 200, map[string]any{"data": map[string]int64{"total_links": links, "total_redirects": clicks}})
}

type createRequest struct {
	URL       string  `json:"url"`
	Alias     string  `json:"custom_alias"`
	ExpiresAt *string `json:"expires_at"`
}

func (a *application) create(w http.ResponseWriter, r *http.Request) {
	if !a.allow(clientKey(r), time.Now()) {
		writeError(w, 429, "RATE_LIMITED", "Too many links created. Try again later.")
		return
	}
	var input createRequest
	if !decodeJSON(w, r, &input) {
		return
	}
	destination, err := validateURL(input.URL)
	if err != nil {
		writeError(w, 400, "INVALID_URL", "A valid HTTP or HTTPS URL without embedded credentials is required.")
		return
	}
	code := input.Alias
	if code != "" {
		if !codePattern.MatchString(code) || reserved[strings.ToLower(code)] {
			writeError(w, 400, "INVALID_ALIAS", "Alias must be 3–32 letters, numbers, hyphens, or underscores and cannot be reserved.")
			return
		}
	} else {
		for attempt := 0; attempt < 3; attempt++ {
			code, err = randomCode()
			if err != nil {
				writeError(w, 500, "INTERNAL_ERROR", "Unable to create link.")
				return
			}
			var exists int
			if err := a.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM links WHERE code=?)", code).Scan(&exists); err != nil {
				writeError(w, 500, "INTERNAL_ERROR", "Unable to create link.")
				return
			}
			if exists == 0 {
				break
			}
			code = ""
		}
		if code == "" {
			writeError(w, 500, "INTERNAL_ERROR", "Unable to create a unique short code.")
			return
		}
	}
	var expires *time.Time
	if input.ExpiresAt != nil && strings.TrimSpace(*input.ExpiresAt) != "" {
		t, parseErr := time.Parse(time.RFC3339, *input.ExpiresAt)
		if parseErr != nil || !t.After(time.Now()) {
			writeError(w, 400, "INVALID_EXPIRATION", "expires_at must be a future RFC3339 timestamp.")
			return
		}
		t = t.UTC()
		expires = &t
	}
	tokenRaw := make([]byte, 32)
	if _, err := rand.Read(tokenRaw); err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Unable to create link.")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(tokenRaw)
	hash := sha256.Sum256([]byte(token))
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var expiration any
	if expires != nil {
		expiration = expires.Format(time.RFC3339Nano)
	}
	if input.Alias != "" {
		if _, err := a.db.ExecContext(r.Context(), `INSERT INTO links(code, original_url, management_token_hash, created_at, updated_at, expires_at) VALUES(?,?,?,?,?,?)`, code, destination, hex.EncodeToString(hash[:]), now, now, expiration); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				writeError(w, 409, "ALIAS_TAKEN", "That short code is already in use.")
				return
			}
			a.logger.Error("create link", "error", err)
			writeError(w, 500, "INTERNAL_ERROR", "Unable to create link.")
			return
		}
	} else {
		inserted := false
		for attempt := 0; attempt < 3; attempt++ {
			code, err = randomCode()
			if err != nil {
				break
			}
			if _, err = a.db.ExecContext(r.Context(), `INSERT INTO links(code, original_url, management_token_hash, created_at, updated_at, expires_at) VALUES(?,?,?,?,?,?)`, code, destination, hex.EncodeToString(hash[:]), now, now, expiration); err == nil {
				inserted = true
				break
			}
			if !strings.Contains(strings.ToLower(err.Error()), "unique") {
				break
			}
		}
		if !inserted {
			a.logger.Error("create link", "error", err)
			writeError(w, 500, "INTERNAL_ERROR", "Unable to create a unique short code.")
			return
		}
	}
	var exp *string
	if expires != nil {
		value := expires.Format(time.RFC3339)
		exp = &value
	}
	writeJSON(w, 201, map[string]any{"data": map[string]any{"code": code, "original_url": destination, "short_url": a.baseURL + "/s/" + code, "created_at": now, "expires_at": exp, "click_count": 0, "management_token": token}})
}

func validateURL(raw string) (string, error) {
	if len(raw) == 0 || len(raw) > maxURLLength || strings.TrimSpace(raw) != raw {
		return "", errors.New("invalid length or whitespace")
	}
	if strings.ContainsAny(raw, " 	\r\n") {
		return "", errors.New("URL contains whitespace")
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("invalid URL")
	}
	if strings.ContainsAny(u.Host, "\r\n\\ ") {
		return "", errors.New("invalid host")
	}
	return u.String(), nil
}
func randomCode() (string, error) {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b)[:12], nil
}
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, 413, "CONTENT_TOO_LARGE", "Request body is too large.")
		} else {
			writeError(w, 400, "INVALID_JSON", "Request body must be valid JSON.")
		}
		return false
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, 400, "INVALID_JSON", "Request body must contain one JSON value.")
		return false
	}
	return true
}
func (a *application) authorized(r *http.Request, code string) bool {
	provided := r.Header.Get("Authorization")
	if !strings.HasPrefix(provided, "Bearer ") {
		return false
	}
	var stored string
	if a.db.QueryRowContext(r.Context(), "SELECT management_token_hash FROM links WHERE code=?", code).Scan(&stored) != nil {
		return false
	}
	hash := sha256.Sum256([]byte(strings.TrimPrefix(provided, "Bearer ")))
	return subtleEqual(stored, hex.EncodeToString(hash[:]))
}
func subtleEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (a *application) getLink(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !codePattern.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	if !a.authorized(r, code) {
		writeError(w, 401, "UNAUTHORIZED", "A valid management token is required.")
		return
	}
	l, err := a.lookup(r.Context(), code)
	if err != nil {
		writeError(w, 404, "NOT_FOUND", "Link not found.")
		return
	}
	writeJSON(w, 200, map[string]any{"data": l})
}
func (a *application) getStats(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !codePattern.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	if !a.authorized(r, code) {
		writeError(w, 401, "UNAUTHORIZED", "A valid management token is required.")
		return
	}
	var count int64
	var created string
	if err := a.db.QueryRowContext(r.Context(), "SELECT click_count,created_at FROM links WHERE code=?", code).Scan(&count, &created); err != nil {
		writeError(w, 404, "NOT_FOUND", "Link not found.")
		return
	}
	writeJSON(w, 200, map[string]any{"data": map[string]any{"code": code, "click_count": count, "created_at": created}})
}
func (a *application) update(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !codePattern.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	if !a.authorized(r, code) {
		writeError(w, 401, "UNAUTHORIZED", "A valid management token is required.")
		return
	}
	var input struct {
		Active    *bool   `json:"active"`
		ExpiresAt *string `json:"expires_at"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Active == nil && input.ExpiresAt == nil {
		writeError(w, 400, "INVALID_REQUEST", "Provide active or expires_at.")
		return
	}
	var expiration any
	if input.ExpiresAt != nil && strings.TrimSpace(*input.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, *input.ExpiresAt)
		if err != nil || !t.After(time.Now()) {
			writeError(w, 400, "INVALID_EXPIRATION", "expires_at must be a future RFC3339 timestamp or empty.")
			return
		}
		expiration = t.UTC().Format(time.RFC3339Nano)
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if input.Active != nil {
		active := 0
		if *input.Active {
			active = 1
		}
		if _, err := a.db.ExecContext(r.Context(), "UPDATE links SET is_active=?,updated_at=? WHERE code=?", active, time.Now().UTC().Format(time.RFC3339Nano), code); err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "Unable to update link.")
			return
		}
	}
	if input.ExpiresAt != nil {
		if _, err := a.db.ExecContext(r.Context(), "UPDATE links SET expires_at=?,updated_at=? WHERE code=?", expiration, time.Now().UTC().Format(time.RFC3339Nano), code); err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "Unable to update link.")
			return
		}
	}
	a.cache.invalidate(code)
	writeJSON(w, 200, map[string]string{"status": "updated"})
}
func (a *application) delete(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !codePattern.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	if !a.authorized(r, code) {
		writeError(w, 401, "UNAUTHORIZED", "A valid management token is required.")
		return
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	result, err := a.db.ExecContext(r.Context(), "DELETE FROM links WHERE code=?", code)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Unable to delete link.")
		return
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		writeError(w, 404, "NOT_FOUND", "Link not found.")
		return
	}
	a.cache.invalidate(code)
	w.WriteHeader(204)
}
func (a *application) redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !codePattern.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	now := time.Now()
	target, ok := a.cache.get(code, now)
	if !ok {
		var active int
		var expiration sql.NullString
		err := a.db.QueryRowContext(r.Context(), "SELECT original_url,is_active,expires_at FROM links WHERE code=?", code).Scan(&target, &active, &expiration)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.NotFound(w, r)
			} else {
				writeError(w, 500, "INTERNAL_ERROR", "Unable to resolve link.")
			}
			return
		}
		if active == 0 {
			http.NotFound(w, r)
			return
		}
		until := now.Add(a.cacheDuration())
		if expiration.Valid {
			exp, err := time.Parse(time.RFC3339Nano, expiration.String)
			if err != nil {
				writeError(w, 500, "INTERNAL_ERROR", "Unable to resolve link.")
				return
			}
			if !exp.After(now) {
				writeError(w, 410, "LINK_EXPIRED", "This link has expired.")
				return
			}
			if exp.Before(until) {
				until = exp
			}
		}
		a.cache.put(code, target, until)
	}
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	var active int
	var expiration sql.NullString
	if err := a.db.QueryRowContext(r.Context(), "SELECT is_active,expires_at FROM links WHERE code=?", code).Scan(&active, &expiration); err != nil {
		http.NotFound(w, r)
		return
	}
	if active == 0 {
		http.NotFound(w, r)
		return
	}
	if expiration.Valid {
		exp, err := time.Parse(time.RFC3339Nano, expiration.String)
		if err != nil {
			writeError(w, 500, "INTERNAL_ERROR", "Unable to resolve link.")
			return
		}
		if !exp.After(now) {
			a.cache.invalidate(code)
			writeError(w, 410, "LINK_EXPIRED", "This link has expired.")
			return
		}
	}
	result, err := a.db.ExecContext(r.Context(), "UPDATE links SET click_count=click_count+1 WHERE code=? AND is_active=1", code)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Unable to record redirect.")
		return
	}
	updated, err := result.RowsAffected()
	if err != nil || updated != 1 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}
func (a *application) cacheDuration() time.Duration { return a.cacheTTL }
func (a *application) lookup(ctx context.Context, code string) (link, error) {
	var l link
	var active int
	var expiration sql.NullString
	err := a.db.QueryRowContext(ctx, "SELECT code,original_url,created_at,expires_at,click_count,is_active FROM links WHERE code=?", code).Scan(&l.Code, &l.OriginalURL, &l.CreatedAt, &expiration, &l.ClickCount, &active)
	if err != nil {
		return l, err
	}
	l.Active = active == 1
	if expiration.Valid {
		l.ExpiresAt = &expiration.String
	}
	return l, nil
}
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return "local"
	}
	return host
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
