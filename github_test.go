package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type ghMock func(*http.Request) *http.Response

func (f ghMock) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func ghReply(s string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(s))}
}
func TestGithubInputs(t *testing.T) {
	for _, s := range []string{"https://github.com/user/mod.git/", "user/mod"} {
		if r, e := githubRepo(s); e != nil || r != "user/mod" {
			t.Fatal(r, e)
		}
	}
	for _, s := range []string{"http://github.com/u/r", "https://github.com.evil/u/r", "https://user@github.com/u/r", "u/../x", "u/..", "u/a?x", "u/%2f", "u/r#x", "u/r/extra"} {
		if _, e := githubRepo(s); e == nil {
			t.Fatal(s)
		}
	}
	for _, v := range [][3]string{{"1.0", "v1.0.0", "Up to date"}, {"1.0.0-alpha.9", "1.0.0-alpha.10", "Update available"}, {"1.0.0", "1.0.0-beta.1", "Installed ahead"}, {"dev", "1.1.1", "Cannot compare versions"}} {
		if versionStatus(v[0], v[1]) != v[2] {
			t.Fatal(v)
		}
	}
}
func TestVersionCheck(t *testing.T) {
	g := githubClient{transport: ghMock(func(r *http.Request) *http.Response {
		if r.URL.String() != "https://api.github.com/repos/example/test/releases?per_page=100" || r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected version request")
		}
		return ghReply(`[{"tag_name":"v2.0.0","draft":true},{"tag_name":"v1.0.0-alpha.10","assets":[{"name":"test.zip","id":42,"size":4,"digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]},{"tag_name":"v3.0.0"}]`)
	})}
	got := g.check(context.Background(), ghCheck{"example", "Example", "https://github.com/example/test", "1.0.0-alpha.9"})
	if got.summary != "Update available" || got.available != "1.0.0-alpha.10" {
		t.Fatal(got)
	}
}
func TestRequiredMetadata(t *testing.T) {
	for _, fields := range []string{`"author":"Author"`, `"url":"https://github.com/a/b"`, `"url":"https://example.org/a/b","author":"A"`, `"author":" ","url":"https://github.com/a/b"`} {
		if _, e := parseMod("x", []byte(`{"api":1,"id":"test","name":"Test","version":"1.0",`+fields+`}`), []byte("-- test")); e == nil {
			t.Fatal(fields)
		}
	}
}
func TestGithubRedirect(t *testing.T) {
	ctx := context.Background()
	g := githubClient{transport: ghMock(func(r *http.Request) *http.Response {
		if r.URL.Host != "api.github.com" {
			t.Fatal("untrusted redirect followed")
		}
		res := ghReply("")
		res.StatusCode = 302
		res.Header.Set("Location", "https://example.org/?secret=sensitive")
		return res
	})}
	_, e := g.latest(ctx, "alice/demo")
	if e == nil || strings.Contains(e.Error(), "sensitive") || strings.Contains(e.Error(), "do-not-log") {
		t.Fatal("redirect")
	}
}
func TestGithubManifest(t *testing.T) {
	p, e := parseMod("x", []byte(`{"id":"quartz","api":1,"version":"1.2","name":"Quartz","author":"Test","url":"https://github.com/example/quartz"}`), []byte("-- sample"))
	if e != nil || p.URL != "https://github.com/example/quartz" {
		t.Fatal(p.URL, e)
	}
}
