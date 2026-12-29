package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type ghMock func(*http.Request) *http.Response

func (f ghMock) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func ghReply(s string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(s))}
}
func ghFixture(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, value := range map[string]string{"dse.json": `{"api":1,"id":"meteor","version":"1.0.0-alpha.10","name":"Meteor","permissions":[]}`, "main.lua": "-- test", "content/spellDB.xml": `<spellDB><spell name="Meteor" type="self"/></spellDB>`} {
		w, e := z.Create("org-test-000000/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(value)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.String()
}

func TestGithubLoginID(t *testing.T) {
	const other = "Iv1234567890123456"
	if !publicClient.MatchString(defaultGithubClientID) || githubLoginID("", "") != defaultGithubClientID ||
		githubLoginID("broken", "https://github.com/example/repo") != defaultGithubClientID ||
		githubLoginID(other, "") != other || githubLoginID(defaultGithubClientID, other) != other {
		t.Fatal("unexpected GitHub app selection")
	}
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
func TestGithubInstall(t *testing.T) {
	ctx := context.Background()
	data := ghFixture(t)
	g := githubClient{token: "session", transport: ghMock(func(r *http.Request) *http.Response {
		if r.URL.Host == "release-assets.githubusercontent.com" {
			if r.Header.Get("Authorization") != "" {
				t.Fatal("exposed token")
			}
			return ghReply(data)
		}
		if r.Header.Get("Authorization") != "Bearer session" || r.URL.Host != "api.github.com" {
			t.Fatal("auth")
		}
		switch r.URL.Path {
		case "/repos/org/test/releases":
			return ghReply(fmt.Sprintf(`[{"tag_name":"v1.0.0-alpha.10","prerelease":true,"assets":[{"id":52,"name":"meteor.zip","size":%d,"digest":"sha256:%x"}]}]`, len(data), sha256.Sum256([]byte(data))))
		case "/repos/org/test/tags":
			return ghReply(`[{"name":"v1.0.0-alpha.9"},{"name":"nightly"}]`)
		case "/repos/org/test/releases/assets/52":
			res := ghReply("")
			res.StatusCode = 302
			res.Header.Set("Location", "https://release-assets.githubusercontent.com/download")
			return res
		}
		t.Fatal(r.URL)
		return nil
	})}
	v, e := g.latest(ctx, "org/test")
	if e != nil || v.tag != "v1.0.0-alpha.10" {
		t.Fatal(v, e)
	}
	x, e := g.download(ctx, v)
	if e != nil {
		t.Fatal(e)
	}
	home := t.TempDir()
	if e = os.Mkdir(filepath.Join(home, "Mods"), 0700); e != nil {
		t.Fatal(e)
	}
	l, e := loadLibrary(home)
	if e != nil {
		t.Fatal(e)
	}
	l.choices.Enabled[x.pkg.ID] = x.pkg.digest
	if e = l.addGithub(v.repo, x); e != nil {
		t.Fatal(e)
	}
	if e = l.addGithub(v.repo, x); e == nil {
		t.Fatal("overwrote existing package")
	}
	l, e = loadLibrary(home)
	if e != nil || len(l.entries) != 1 || l.choices.selected(l.entries[0]) || l.repository(l.entries[0].pkg) != "org/test" {
		t.Fatal("install or source persistence", e)
	}
	v.assets[0].Digest = "bad"
	if _, e = g.download(ctx, v); e == nil {
		t.Fatal("accepted bad digest")
	}
}
func TestGithubSourceArchive(t *testing.T) {
	data := ghFixture(t)
	g := githubClient{transport: ghMock(func(r *http.Request) *http.Response {
		if r.Header.Get("Authorization") != "" {
			t.Fatal("unnecessary auth")
		}
		if strings.Contains(r.URL.Path, "/zipball/") {
			return ghReply(data)
		}
		return ghReply("[]")
	})}
	ctx := context.Background()
	s := g.check(ctx, ghCheck{"meteor", "Meteor", "org/test", "0.9.9"})
	if s.summary != "Update available" {
		t.Fatal(s)
	}
	if _, e := g.download(ctx, ghVersion{repo: "org/test", tag: "v2.0.0"}); e == nil {
		t.Fatal("tag version mismatch")
	}
	for _, body := range []string{"no ZIP", strings.Repeat("x", maxZip+1)} {
		bad := githubClient{transport: ghMock(func(*http.Request) *http.Response { return ghReply(body) })}
		if _, e := bad.download(ctx, ghVersion{repo: "org/test"}); e == nil {
			t.Fatal("invalid zip")
		}
	}
}
func TestGithubDevice(t *testing.T) {
	n := 0
	g := githubClient{transport: ghMock(func(r *http.Request) *http.Response {
		n++
		if r.Method != "POST" || r.URL.Host != "github.com" || r.Header.Get("Authorization") != "" {
			t.Fatal("bad device flow")
		}
		if n == 1 {
			return ghReply(`{"device_code":"0123456789012345678901234567890123456789","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`)
		}
		if r.FormValue("client_id") != "Iv1234567890123456" || r.FormValue("device_code") == "" {
			t.Fatal("missing fields")
		}
		if n == 2 {
			return ghReply(`{"error":"authorization_pending"}`)
		}
		if n == 3 {
			return ghReply(`{"error":"slow_down","interval":10}`)
		}
		return ghReply(`{"access_token":"example","refresh_token":"discard"}`)
	})}
	ctx := context.Background()
	id := "Iv1234567890123456"
	d, e := g.begin(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	var delays []time.Duration
	token, e := g.authorize(ctx, id, d, func(ctx context.Context, delay time.Duration) error { delays = append(delays, delay); return nil })
	if e != nil || token != "example" || fmt.Sprint(delays) != "[5s 5s 10s]" {
		t.Fatal(e, delays)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = g.authorize(cancelled, id, d, pauseLogin); e == nil {
		t.Fatal("cancel failed")
	}
}
func TestGithubDenialAndRedirect(t *testing.T) {
	ctx := context.Background()
	for _, reason := range []string{"access_denied", "expired_token", "invalid_grant"} {
		g := githubClient{transport: ghMock(func(r *http.Request) *http.Response {
			return ghReply(`{"error":"` + reason + `","access_token":"not-authorized"}`)
		})}
		token, e := g.authorize(ctx, "Iv1234567890123456", deviceGrant{}, func(context.Context, time.Duration) error { return nil })
		if e == nil || token != "" || strings.Contains(e.Error(), "not-authorized") {
			t.Fatal("authorization failure", reason)
		}
	}
	g := githubClient{token: "do-not-log", transport: ghMock(func(r *http.Request) *http.Response {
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
	p, e := parseMod("x", []byte(`{"id":"quartz","api":1,"version":"1.2","name":"Quartz","repository":"https://github.com/example/quartz"}`), []byte("-- sample"))
	if e != nil || p.Repository != "example/quartz" {
		t.Fatal(p.Repository, e)
	}
}
