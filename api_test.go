package main

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte("test-only-secret")

func init() {
	gin.SetMode(gin.TestMode)
	gin.DefaultWriter = ioutil.Discard
}

func signToken(t *testing.T, scope string, expires time.Time, secret []byte) string {
	t.Helper()
	claims := Claims{
		Scope: scope,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "ops",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func newTestAPI(t *testing.T) (*gin.Engine, *Store) {
	t.Helper()
	store := NewStore()
	return NewRouter(store, NewChecker(2*time.Second, store), testSecret, t.TempDir()), store
}

func do(router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	router, _ := newTestAPI(t)
	rec := do(router, http.MethodGet, "/healthz", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("GET /healthz = %d %s", rec.Code, rec.Body.String())
	}
}

func TestAddTarget(t *testing.T) {
	hour := time.Now().Add(time.Hour)
	valid := `{"name":"docs","url":"https://docs.example.com/"}`

	tests := []struct {
		name  string
		token string
		body  string
		want  int
	}{
		{"no token", "", valid, http.StatusUnauthorized},
		{"wrong secret", signToken(t, "write", hour, []byte("other")), valid, http.StatusUnauthorized},
		{"expired", signToken(t, "write", time.Now().Add(-time.Minute), testSecret), valid, http.StatusUnauthorized},
		{"read scope", signToken(t, "read", hour, testSecret), valid, http.StatusForbidden},
		{"missing url", signToken(t, "write", hour, testSecret), `{"name":"docs"}`, http.StatusBadRequest},
		{"not a url", signToken(t, "write", hour, testSecret), `{"name":"docs","url":"docs"}`, http.StatusBadRequest},
		{"created", signToken(t, "write", hour, testSecret), valid, http.StatusCreated},
		{"duplicate", signToken(t, "write", hour, testSecret), valid, http.StatusConflict},
	}

	router, store := newTestAPI(t)
	for _, tc := range tests {
		rec := do(router, http.MethodPost, "/api/targets", tc.token, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: POST /api/targets = %d, want %d (%s)", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	if got := store.Targets(); len(got) != 1 || got[0].Name != "docs" {
		t.Errorf("targets = %+v, want only docs", got)
	}
}

func TestChecksAndStatus(t *testing.T) {
	site := newSite(t)
	router, store := newTestAPI(t)
	store.AddTarget(Target{Name: "home", URL: site.URL + "/"})
	store.AddTarget(Target{Name: "down", URL: site.URL + "/down"})

	rec := do(router, http.MethodGet, "/api/status", "", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"checked":true`) {
		t.Fatalf("status before checks = %d %s", rec.Code, rec.Body.String())
	}

	token := signToken(t, "write", time.Now().Add(time.Hour), testSecret)
	rec = do(router, http.MethodPost, "/api/checks", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/checks = %d %s", rec.Code, rec.Body.String())
	}
	var checks struct {
		Results []Result `json:"results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &checks); err != nil || len(checks.Results) != 2 {
		t.Fatalf("checks body %s (err %v)", rec.Body.String(), err)
	}

	rec = do(router, http.MethodGet, "/api/status", "", "")
	var status struct {
		Targets []struct {
			Name    string `json:"name"`
			Checked bool   `json:"checked"`
			Up      bool   `json:"up"`
			Title   string `json:"title"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"home": true, "down": false}
	for _, s := range status.Targets {
		if !s.Checked || s.Up != want[s.Name] {
			t.Errorf("status of %s = %+v, want up %v", s.Name, s, want[s.Name])
		}
	}
}

func TestExportCSV(t *testing.T) {
	site := newSite(t)
	router, store := newTestAPI(t)
	store.AddTarget(Target{Name: "home", URL: site.URL + "/"})
	writeToken := signToken(t, "write", time.Now().Add(time.Hour), testSecret)
	readToken := signToken(t, "read", time.Now().Add(time.Hour), testSecret)

	if rec := do(router, http.MethodPost, "/api/checks", writeToken, ""); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/checks = %d", rec.Code)
	}
	if rec := do(router, http.MethodGet, "/api/export", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("export without token = %d, want 401", rec.Code)
	}

	rec := do(router, http.MethodGet, "/api/export?name=weekly", readToken, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/export = %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="weekly.csv"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "checked_at,target,url,up") || !strings.Contains(lines[1], ",home,") {
		t.Errorf("export body = %q", rec.Body.String())
	}
}
