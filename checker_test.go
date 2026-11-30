package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newSite serves a few pages for the checker to visit.
func newSite(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, "<!doctype html><html><head><title> Shop home </title></head><body><h1>Hi</h1></body></html>")
		case "/no-title":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<p>no title here</p>")
		case "/down":
			http.Error(w, "maintenance", http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheck(t *testing.T) {
	site := newSite(t)

	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()

	tests := []struct {
		name       string
		target     Target
		wantUp     bool
		wantStatus int
		wantTitle  string
		wantError  bool
	}{
		{"html page", Target{Name: "home", URL: site.URL + "/"}, true, 200, "Shop home", false},
		{"page without title", Target{Name: "plain", URL: site.URL + "/no-title"}, true, 200, "", false},
		{"server error", Target{Name: "down", URL: site.URL + "/down"}, false, 503, "", false},
		{"expected status", Target{Name: "maint", URL: site.URL + "/down", ExpectStatus: 503}, true, 503, "", false},
		{"not found", Target{Name: "gone", URL: site.URL + "/gone"}, false, 404, "", false},
		{"connection refused", Target{Name: "off", URL: closedURL}, false, 0, "", true},
		{"bad url", Target{Name: "bad", URL: "://nope"}, false, 0, "", true},
	}

	c := NewChecker(2*time.Second, NewStore())
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := c.Check(context.Background(), tc.target)
			if r.Up != tc.wantUp {
				t.Errorf("Up = %v, want %v (error %q)", r.Up, tc.wantUp, r.Error)
			}
			if r.StatusCode != tc.wantStatus {
				t.Errorf("StatusCode = %d, want %d", r.StatusCode, tc.wantStatus)
			}
			if r.Title != tc.wantTitle {
				t.Errorf("Title = %q, want %q", r.Title, tc.wantTitle)
			}
			if (r.Error != "") != tc.wantError {
				t.Errorf("Error = %q, want error %v", r.Error, tc.wantError)
			}
			if r.Target != tc.target.Name || r.CheckedAt.IsZero() {
				t.Errorf("result not labelled: %+v", r)
			}
		})
	}
}

func TestCheckAllRecordsResults(t *testing.T) {
	site := newSite(t)
	store := NewStore()
	store.AddTarget(Target{Name: "home", URL: site.URL + "/"})
	store.AddTarget(Target{Name: "down", URL: site.URL + "/down"})

	results := NewChecker(2*time.Second, store).CheckAll(context.Background())
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].Target != "down" || results[1].Target != "home" {
		t.Errorf("results not sorted by target name: %s, %s", results[0].Target, results[1].Target)
	}
	home, ok := store.Latest("home")
	if !ok || !home.Up || home.Title != "Shop home" {
		t.Errorf("Latest(home) = %+v, %v", home, ok)
	}
}

func TestPageTitle(t *testing.T) {
	tests := []struct {
		page string
		want string
	}{
		{"<html><head><title>Status</title></head></html>", "Status"},
		{"<title>\n  Spaced out \n</title>", "Spaced out"},
		{"<html><body><svg><title>icon</title></svg></body></html>", "icon"},
		{"<html><body>nothing</body></html>", ""},
		{"", ""},
	}
	for _, tc := range tests {
		if got := pageTitle(tc.page); got != tc.want {
			t.Errorf("pageTitle(%q) = %q, want %q", tc.page, got, tc.want)
		}
	}
}
