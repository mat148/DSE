package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const officialRepo = "mat148/DSE"

var repoName = regexp.MustCompile(`^(?:https://github\.com/)?([a-zA-Z0-9][a-zA-Z0-9-]{0,38})/([a-zA-Z0-9_.-]{1,100})/?$`)

func githubRepo(raw string) (string, error) {
	parts := repoName.FindStringSubmatch(strings.TrimSpace(raw))
	if parts != nil {
		name := strings.TrimSuffix(parts[2], ".git")
		if name != "" && name != "." && name != ".." {
			return parts[1] + "/" + name, nil
		}
	}
	return "", errors.New("enter a GitHub repository URL or owner/repository")
}

type githubClient struct {
	token     string
	transport http.RoundTripper
}

func (g githubClient) request(ctx context.Context, path string, form url.Values, limit int) ([]byte, error) {
	method, endpoint := "GET", "https://api.github.com"+path
	var body io.Reader
	if form != nil {
		method, endpoint, body = "POST", "https://github.com/login/"+path, strings.NewReader(form.Encode())
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil {
		return nil, errors.New("invalid GitHub request")
	}
	req.Header.Set("User-Agent", "DSE/"+alphaVersion)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		if g.token != "" {
			req.Header.Set("Authorization", "Bearer "+g.token)
		}
		if strings.Contains(path, "/releases/assets/") {
			req.Header.Set("Accept", "application/octet-stream")
		}
	}
	client := http.Client{Timeout: 25 * time.Second, Transport: g.transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		r.Header.Del("Authorization")
		r.Header.Del("Referer")
		if form != nil || len(via) > 3 || r.URL.User != nil || r.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		switch r.URL.Host {
		case "codeload.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
		return http.ErrUseLastResponse
	}}
	resp, e := client.Do(req)
	if e != nil {
		return nil, errors.New("GitHub request failed. Check the connection and retry")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401:
		return nil, errors.New("GitHub authorization expired. Sign in again")
	case 403, 429:
		return nil, errors.New("GitHub denied access or rate limited the request")
	case 404:
		return nil, errors.New("repository or file unavailable. Check the URL and private repository access")
	default:
		return nil, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if e != nil {
		return nil, errors.New("incomplete GitHub response")
	}
	if len(b) > limit {
		return nil, errors.New("GitHub response exceeds the size limit")
	}
	return b, nil
}
func (g githubClient) json(ctx context.Context, path string, form url.Values, v any) error {
	b, e := g.request(ctx, path, form, 2<<20)
	if e != nil {
		return e
	}
	if json.Unmarshal(b, v) != nil {
		return errors.New("unexpected GitHub response")
	}
	return nil
}

type ghAsset struct {
	ID           int64
	Name, Digest string
	Size         int64
}
type ghRelease struct {
	Tag    string `json:"tag_name"`
	Draft  bool
	Assets []ghAsset
}
type ghVersion struct {
	repo, tag string
	assets    []ghAsset
}

func versionKey(s string) string { return "v" + strings.TrimPrefix(s, "v") }
func (g githubClient) latest(ctx context.Context, repo string) (ghVersion, error) {
	repo, e := githubRepo(repo)
	if e != nil {
		return ghVersion{}, e
	}
	best := ghVersion{repo: repo}
	consider := func(s string, a []ghAsset) {
		v := versionKey(s)
		if semver.IsValid(v) && semver.Compare(v, versionKey(best.tag)) > 0 {
			best.tag = s
			best.assets = a
		}
	}
	var releases []ghRelease
	if e = g.json(ctx, "/repos/"+repo+"/releases?per_page=100", nil, &releases); e != nil {
		return best, e
	}
	for _, r := range releases {
		if !r.Draft {
			consider(r.Tag, r.Assets)
		}
	}
	var tags []struct{ Name string }
	if e = g.json(ctx, "/repos/"+repo+"/tags?per_page=100", nil, &tags); e != nil {
		return best, e
	}
	for _, t := range tags {
		consider(t.Name, nil)
	}
	return best, nil
}

type ghInstall struct {
	pkg    modPackage
	data   []byte
	source string
}

func (g githubClient) download(ctx context.Context, v ghVersion) (ghInstall, error) {
	var none ghInstall
	ref := v.tag
	if ref == "" {
		ref = "HEAD"
	}
	path := "/repos/" + v.repo + "/zipball/" + ref
	source := "tag " + ref
	if v.tag == "" {
		source = "untagged default branch"
	}
	var asset *ghAsset
	for i, a := range v.assets {
		if !strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
			continue
		}
		if asset != nil {
			return none, errors.New("multiple release ZIPs. Choose a mod manually using Add ZIP")
		}
		asset = &v.assets[i]
	}
	if asset != nil {
		if asset.ID <= 0 || asset.Size < 1 || asset.Size > maxZip {
			return none, errors.New("invalid release ZIP or larger than 2 MiB")
		}
		path = fmt.Sprintf("/repos/%s/releases/assets/%d", v.repo, asset.ID)
		source = "release " + ref
	}
	data, e := g.request(ctx, path, nil, maxZip)
	if e != nil {
		return none, e
	}
	if asset != nil && (int64(len(data)) != asset.Size || asset.Digest != "" && asset.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(data))) {
		return none, errors.New("release ZIP verification failed")
	}
	p, e := readModZip("github.zip", data)
	if e != nil {
		return none, fmt.Errorf("invalid DSE mod: %w", e)
	}
	if v.tag != "" && (!semver.IsValid(versionKey(p.Version)) || semver.Compare(versionKey(p.Version), versionKey(v.tag)) != 0) {
		return none, errors.New("mod version differs from the GitHub tag")
	}
	if p.Repository != "" && !strings.EqualFold(p.Repository, v.repo) {
		return none, errors.New("package declares a different repository")
	}
	return ghInstall{p, data, source}, nil
}
func (l *library) repository(p modPackage) string {
	if repo := l.choices.Repositories[p.ID]; repo != "" {
		return repo
	}
	return p.Repository
}
func (l *library) linkRepo(id, repo string) error {
	repo, e := githubRepo(repo)
	if e != nil {
		return e
	}
	c := l.choices
	c.Repositories = maps.Clone(c.Repositories)
	if c.Repositories == nil {
		c.Repositories = map[string]string{}
	}
	c.Repositories[id] = repo
	return l.saveChoices(c)
}
func (l *library) addGithub(repo string, x ghInstall) error {
	if e := l.refresh(); e != nil {
		return e
	}
	id := x.pkg.ID
	if l.find(id) >= 0 {
		return errors.New("already installed. Existing files left unchanged")
	}
	// A removed ZIP can leave a matching approval behind in settings.
	if _, ok := l.choices.Enabled[id]; ok {
		c := l.choices
		c.Enabled = maps.Clone(c.Enabled)
		delete(c.Enabled, id)
		if e := l.saveChoices(c); e != nil {
			return e
		}
	}
	dest := filepath.Join(l.mods(), id+".zip")
	if e := writeNew(dest, x.data); e != nil {
		return e
	}
	if e := l.linkRepo(id, repo); e != nil {
		return fmt.Errorf("installed but unable to save source: %w", e)
	}
	return l.refresh()
}
func versionStatus(local, remote string) string {
	a, b := versionKey(local), versionKey(remote)
	if !semver.IsValid(a) || !semver.IsValid(b) {
		return "Cannot compare versions"
	}
	switch semver.Compare(a, b) {
	case -1:
		return "Update available"
	case 1:
		return "Installed ahead"
	}
	return "Up to date"
}

type ghCheck struct{ id, name, repo, version string }
type ghStatus struct{ installed, available, summary string }

func (g githubClient) check(ctx context.Context, q ghCheck) ghStatus {
	status := ghStatus{installed: q.version}
	if q.repo == "" {
		status.summary = "No GitHub source"
		return status
	}
	v, e := g.latest(ctx, q.repo)
	if e == nil && v.tag == "" {
		if q.id == "" {
			status.summary = "No version tags"
			return status
		}
		var x ghInstall
		x, e = g.download(ctx, v)
		if e == nil && x.pkg.ID != q.id {
			e = errors.New("repository contains a different mod ID")
		}
		if e == nil {
			status.available = x.pkg.Version
		}
	} else if e == nil {
		status.available = strings.TrimPrefix(v.tag, "v")
	}
	if e != nil {
		status.summary = e.Error()
	} else {
		status.summary = versionStatus(q.version, status.available)
	}
	return status
}
