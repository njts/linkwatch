package main

import (
	"context"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// maxBody is how much of a page is read to find its title.
const maxBody = 1 << 20

// Checker requests each target and records the result.
type Checker struct {
	client *http.Client
	store  *Store
}

// NewChecker returns a checker whose requests give up after timeout.
func NewChecker(timeout time.Duration, store *Store) *Checker {
	return &Checker{client: &http.Client{Timeout: timeout}, store: store}
}

// Run checks every target now and then once per interval until ctx ends.
func (c *Checker) Run(ctx context.Context, interval time.Duration) {
	c.CheckAll(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.CheckAll(ctx)
		}
	}
}

// CheckAll checks every target once, records the results and returns them.
func (c *Checker) CheckAll(ctx context.Context) []Result {
	targets := c.store.Targets()
	results := make([]Result, 0, len(targets))
	for _, t := range targets {
		r := c.Check(ctx, t)
		c.store.Record(r)
		results = append(results, r)
	}
	return results
}

// Check requests one target.
func (c *Checker) Check(ctx context.Context, t Target) Result {
	start := time.Now()
	r := Result{Target: t.Name, URL: t.URL, CheckedAt: start.UTC()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL, nil)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	req.Header.Set("User-Agent", "linkwatch/1.0")

	resp, err := c.client.Do(req)
	r.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer resp.Body.Close()

	r.StatusCode = resp.StatusCode
	r.Up = statusOK(t, resp.StatusCode)

	body, err := ioutil.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		r.Error = fmt.Sprintf("read body: %v", err)
		return r
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		r.Title = pageTitle(string(body))
	}
	return r
}

func statusOK(t Target, code int) bool {
	if t.ExpectStatus != 0 {
		return code == t.ExpectStatus
	}
	return code >= 200 && code < 300
}

// pageTitle returns the text of the page's first <title> element, or "".
func pageTitle(page string) string {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return ""
	}
	var title string
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if title != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "title" && n.FirstChild != nil {
			title = strings.TrimSpace(n.FirstChild.Data)
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	return title
}
