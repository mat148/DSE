package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const officialRepo = "https://github.com/mat148/DSE"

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
	transport http.RoundTripper
}

func (g githubClient) request(ctx context.Context, path string, limit int) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com"+path, nil)
	if e != nil {
		return nil, errors.New("invalid GitHub request")
	}
	req.Header.Set("User-Agent", "DSE/"+alphaVersion)
	req.Header.Set("Accept", "application/json")
	asset := strings.Contains(path, "/releases/assets/")
	if asset {
		req.Header.Set("Accept", "application/octet-stream")
	}
	client := http.Client{Timeout: 75 * time.Second, Transport: g.transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if asset && len(via) <= 3 && r.URL.Scheme == "https" && r.URL.User == nil && (r.URL.Host == "release-assets.githubusercontent.com" || r.URL.Host == "objects.githubusercontent.com") {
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
		return nil, errors.New("GitHub requires authentication. Use Add ZIP for private mods")
	case 403, 429:
		return nil, errors.New("GitHub denied access or rate limited the request")
	case 404:
		return nil, errors.New("repository or file unavailable. Check the URL or use Add ZIP for private mods")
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
func (g githubClient) json(ctx context.Context, path string, v any) error {
	b, e := g.request(ctx, path, 2<<20)
	if e != nil {
		return e
	}
	if json.Unmarshal(b, v) != nil {
		return errors.New("unexpected GitHub response")
	}
	return nil
}

func versionKey(s string) string { return "v" + strings.TrimPrefix(s, "v") }

type releaseAsset struct {
	ID           int64
	Name, Digest string
	Size         int
}
type publishedRelease struct {
	Tag    string `json:"tag_name"`
	Draft  bool
	Assets []releaseAsset
}

func (r publishedRelease) packageFor(core bool) (releaseAsset, error) {
	var match releaseAsset
	for _, a := range r.Assets {
		if !strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
			continue
		}
		if core && a.Name != "DSE-"+strings.TrimPrefix(r.Tag, "v")+"-win-x86.zip" {
			continue
		}
		if match.Name != "" {
			return releaseAsset{}, errors.New("multiple matching ZIPs in release")
		}
		match = a
	}
	if match.ID <= 0 || match.Size <= 0 || len(match.Digest) != 71 || !strings.HasPrefix(match.Digest, "sha256:") {
		return releaseAsset{}, errors.New("missing package or GitHub digest")
	}
	return match, nil
}
func (g githubClient) latest(ctx context.Context, raw string) (publishedRelease, error) {
	repo, err := githubRepo(raw)
	var best publishedRelease
	if err != nil {
		return best, err
	}
	var releases []publishedRelease
	if err = g.json(ctx, "/repos/"+repo+"/releases?per_page=100", &releases); err != nil {
		return best, err
	}
	for _, r := range releases {
		v := versionKey(r.Tag)
		if r.Draft || !semver.IsValid(v) || semver.Compare(v, versionKey(best.Tag)) <= 0 {
			continue
		}
		if _, e := r.packageFor(raw == officialRepo); e == nil {
			best = r
		}
	}
	if best.Tag == "" {
		return best, errors.New("no packaged GitHub release found")
	}
	return best, nil
}

func (g githubClient) download(ctx context.Context, q ghCheck, version string) ([]byte, error) {
	if q.id == "" && q.repo != officialRepo {
		return nil, errors.New("invalid DSE source")
	}
	r, e := g.latest(ctx, q.repo)
	if e != nil {
		return nil, e
	}
	if strings.TrimPrefix(r.Tag, "v") != version || versionStatus(q.version, version) != "Update available" {
		return nil, errors.New("release changed. Check again")
	}
	a, e := r.packageFor(q.id == "")
	if e != nil {
		return nil, e
	}
	limit := maxZip
	if q.id == "" {
		limit = 24 << 20
	}
	if a.Size > limit {
		return nil, errors.New("release exceeds package size limit")
	}
	repo, _ := githubRepo(q.repo)
	b, e := g.request(ctx, fmt.Sprintf("/repos/%s/releases/assets/%d", repo, a.ID), a.Size)
	if e != nil {
		return nil, e
	}
	if len(b) != a.Size || fmt.Sprintf("sha256:%x", sha256.Sum256(b)) != a.Digest {
		return nil, errors.New("release size or SHA-256 mismatch")
	}
	return b, nil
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
	if e != nil {
		status.summary = e.Error()
	} else {
		status.available = strings.TrimPrefix(v.Tag, "v")
		status.summary = versionStatus(q.version, status.available)
	}
	return status
}
