package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func testApp(t *testing.T) *application {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.Name()+"?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE links (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE, original_url TEXT NOT NULL, management_token_hash TEXT NOT NULL, click_count INTEGER NOT NULL DEFAULT 0, is_active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, expires_at TEXT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &application{db: db, cache: newCache(2), cacheTTL: time.Minute, baseURL: "http://localhost:8080", logger: discardLogger(), rate: make(map[string]bucket), rateLimit: 100}
}

func TestValidateURL(t *testing.T) {
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{"https://example.com/path", true}, {"http://localhost:8080", true}, {"javascript:alert(1)", false}, {"https://u:p@example.com", false}, {"//example.com", false}, {"https://example.com/with space", false}, {" https://example.com", false}, {strings.Repeat("a", maxURLLength+1), false},
	} {
		_, err := validateURL(tc.input)
		if (err == nil) != tc.valid {
			t.Errorf("validateURL(%q) error=%v, valid=%v", tc.input, err, tc.valid)
		}
	}
}
func TestAliasValidationAndConflict(t *testing.T) {
	a := testApp(t)
	for _, alias := range []string{"ab", "api", "bad.alias", "a name"} {
		if codePattern.MatchString(alias) && !reserved[alias] {
			t.Fatalf("test alias %q should not be invalid", alias)
		}
	}
	for _, alias := range []string{"valid-1", "A_b"} {
		if !codePattern.MatchString(alias) || reserved[strings.ToLower(alias)] {
			t.Fatalf("test alias %q should be valid", alias)
		}
	}
	first := createLink(t, a, `{"url":"https://example.com","custom_alias":"guide"}`)
	if first.Code != 201 {
		t.Fatalf("create: %d %s", first.Code, first.Body.String())
	}
	second := createLink(t, a, `{"url":"https://example.org","custom_alias":"guide"}`)
	if second.Code != 409 {
		t.Fatalf("duplicate alias: got %d", second.Code)
	}
}
func TestManagementAndAtomicRedirectCount(t *testing.T) {
	a := testApp(t)
	created := createLink(t, a, `{"url":"https://example.com/landing","custom_alias":"landing"}`)
	var response struct {
		Data struct {
			Token string `json:"management_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.Token == "" {
		t.Fatal("creation did not return management token")
	}
	unauthorized := httptest.NewRecorder()
	a.routes().ServeHTTP(unauthorized, httptest.NewRequest("GET", "/api/v1/links/landing/stats", nil))
	if unauthorized.Code != 401 {
		t.Fatalf("unauthorized stats: %d", unauthorized.Code)
	}
	for i := 0; i < 4; i++ {
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/s/landing", nil))
		if w.Code != 302 || w.Header().Get("Location") != "https://example.com/landing" {
			t.Fatalf("redirect %d: status %d", i, w.Code)
		}
	}
	var count int64
	if err := a.db.QueryRow("SELECT click_count FROM links WHERE code='landing'").Scan(&count); err != nil || count != 4 {
		t.Fatalf("click_count=%d err=%v", count, err)
	}
	request := httptest.NewRequest("PATCH", "/api/v1/links/landing", strings.NewReader(`{"active":false}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+response.Data.Token)
	updated := httptest.NewRecorder()
	a.routes().ServeHTTP(updated, request)
	if updated.Code != 200 {
		t.Fatalf("authorized update: %d %s", updated.Code, updated.Body.String())
	}
	gone := httptest.NewRecorder()
	a.routes().ServeHTTP(gone, httptest.NewRequest("GET", "/s/landing", nil))
	if gone.Code != 404 {
		t.Fatalf("disabled target should not redirect: %d", gone.Code)
	}
}
func TestExpiredLinkAndInvalidation(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`INSERT INTO links(code,original_url,management_token_hash,created_at,updated_at,expires_at) VALUES('old','https://example.com','x',?,?,?)`, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano), time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/s/old", nil))
	if w.Code != 410 {
		t.Fatalf("expired link: got %d", w.Code)
	}
	a.cache.put("cached", "https://example.com", time.Now().Add(time.Minute))
	if _, ok := a.cache.get("cached", time.Now()); !ok {
		t.Fatal("expected cache hit")
	}
	a.cache.invalidate("cached")
	if _, ok := a.cache.get("cached", time.Now()); ok {
		t.Fatal("invalidation failed")
	}
}
func TestCacheTTLAndCapacity(t *testing.T) {
	c := newCache(1)
	now := time.Now()
	c.put("a", "url", now.Add(-time.Second))
	if _, ok := c.get("a", now); ok {
		t.Fatal("expired entry hit")
	}
	c.put("b", "url", now.Add(time.Minute))
	c.put("c", "url", now.Add(time.Minute))
	if len(c.items) > 1 {
		t.Fatalf("capacity exceeded: %d", len(c.items))
	}
}
func TestCreateRandomCodePersists(t *testing.T) {
	a := testApp(t)
	first := createLink(t, a, `{"url":"https://example.com/first"}`)
	second := createLink(t, a, `{"url":"https://example.com/second"}`)
	if first.Code != 201 || second.Code != 201 {
		t.Fatalf("create statuses: %d %d", first.Code, second.Code)
	}
	var one, two string
	var aResp, bResp struct {
		Data struct {
			Code string `json:"code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &aResp); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second.Body.Bytes(), &bResp); err != nil {
		t.Fatal(err)
	}
	one, two = aResp.Data.Code, bResp.Data.Code
	if one == "" || two == "" || one == two {
		t.Fatalf("invalid generated codes: %q, %q", one, two)
	}
	if !codePattern.MatchString(one) || !codePattern.MatchString(two) {
		t.Fatalf("generated codes invalid: %q, %q", one, two)
	}
}
func TestCacheConcurrentAccess(t *testing.T) {
	c := newCache(100)
	now := time.Now()
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func(n int) {
			for j := 0; j < 500; j++ {
				key := string(rune('a' + n))
				c.put(key, "https://example.com", now.Add(time.Minute))
				_, _ = c.get(key, now)
				c.invalidate(key)
			}
			done <- struct{}{}
		}(i)
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
func TestDisableAndDeleteInvalidateCachedRedirect(t *testing.T) {
	a := testApp(t)
	created := createLink(t, a, `{"url":"https://example.com/old","custom_alias":"cache-key"}`)
	var response struct {
		Data struct {
			Token string `json:"management_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"PATCH", "DELETE"} {
		a.cache.put("cache-key", "https://example.com/old", time.Now().Add(time.Minute))
		body := `{"active":false}`
		if method == "DELETE" {
			body = ""
		}
		req := httptest.NewRequest(method, "/api/v1/links/cache-key", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+response.Data.Token)
		if method == "PATCH" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if (method == "PATCH" && w.Code != 200) || (method == "DELETE" && w.Code != 204) {
			t.Fatalf("%s status %d: %s", method, w.Code, w.Body.String())
		}
		if _, ok := a.cache.get("cache-key", time.Now()); ok {
			t.Fatalf("%s did not invalidate cache", method)
		}
	}
}

func TestUpdateInvalidExpirationDoesNotPartiallyApply(t *testing.T) {
	a := testApp(t)
	created := createLink(t, a, `{"url":"https://example.com","custom_alias":"atomic"}`)
	var response struct {
		Data struct {
			Token string `json:"management_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("PATCH", "/api/v1/links/atomic", strings.NewReader(`{"active":false,"expires_at":"not-a-date"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+response.Data.Token)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, request)
	if w.Code != 400 {
		t.Fatalf("invalid expiration status: %d", w.Code)
	}
	var active int
	if err := a.db.QueryRow("SELECT is_active FROM links WHERE code='atomic'").Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 {
		t.Fatalf("invalid patch partially changed active: %d", active)
	}
}

func TestReadiness(t *testing.T) {
	a := testApp(t)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 200 {
		t.Fatalf("readiness: %d", w.Code)
	}
	if err := a.db.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func createLink(t *testing.T, a *application, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/v1/links", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	return w
}
func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
