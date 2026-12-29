package main

import (
	"context"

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
	client := http.Client{Timeout: 25 * time.Second, Transport: g.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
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
func (g githubClient) latest(ctx context.Context, raw string) (string, error) {
	repo, err := githubRepo(raw)
	if err != nil {
		return "", err
	}
	var tags []struct{ Name string }
	if err = g.json(ctx, "/repos/"+repo+"/tags?per_page=100", &tags); err != nil {
		return "", err
	}
	best := ""
	for _, tag := range tags {
		v := versionKey(tag.Name)
		if semver.IsValid(v) && semver.Compare(v, best) > 0 {
			best = v
		}
	}
	if best == "" {
		return "", errors.New("no version tags found")
	}
	return strings.TrimPrefix(best, "v"), nil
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
		status.available = v
		status.summary = versionStatus(q.version, v)
	}
	return status
}
