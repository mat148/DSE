package main

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"time"
)

// Public registration identifier shared by DSE installations.
const defaultGithubClientID = "Iv23li6t83ibEh9Sah1V"

func githubLoginID(saved, input string) string {
	if publicClient.MatchString(input) {
		return input
	}
	if publicClient.MatchString(saved) {
		return saved
	}
	return defaultGithubClientID
}

const deviceURL = "https://github.com/login/device"

var publicClient = regexp.MustCompile(`^Iv\.?[0-9A-Za-z]{14,30}$`)
var loginCode = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4}$`)

type deviceGrant struct {
	Device   string `json:"device_code"`
	Code     string `json:"user_code"`
	URI      string `json:"verification_uri"`
	Expires  int    `json:"expires_in"`
	Interval int
}

func (g githubClient) begin(ctx context.Context, id string) (deviceGrant, error) {
	var d deviceGrant
	if !publicClient.MatchString(id) {
		return d, errors.New("enter the public GitHub App client ID starting with Iv")
	}
	if e := g.json(ctx, "device/code", url.Values{"client_id": {id}}, &d); e != nil {
		return d, e
	}
	if d.URI != deviceURL || !loginCode.MatchString(d.Code) || len(d.Device) != 40 || d.Expires < 1 || d.Expires > 1800 || d.Interval < 1 || d.Interval > 60 {
		return deviceGrant{}, errors.New("check the GitHub App client ID and enable device flow")
	}
	return d, nil
}
func pauseLogin(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return errors.New("sign-in cancelled or expired")
	case <-time.After(delay):
		return nil
	}
}
func (g githubClient) authorize(ctx context.Context, id string, d deviceGrant, pause func(context.Context, time.Duration) error) (string, error) {
	delay := time.Duration(d.Interval) * time.Second
	for {
		if e := pause(ctx, delay); e != nil {
			return "", e
		}
		var a struct {
			Error    string
			Token    string `json:"access_token"`
			Interval int
		}
		if e := g.json(ctx, "oauth/access_token", url.Values{"client_id": {id}, "device_code": {d.Device}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, &a); e != nil {
			return "", e
		}
		switch a.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			delay += 5 * time.Second
			if a.Interval > 0 && a.Interval < 1800 {
				delay = max(delay, time.Duration(a.Interval)*time.Second)
			}
		case "access_denied":
			return "", errors.New("GitHub sign-in declined")
		case "expired_token":
			return "", errors.New("GitHub code expired. Sign in again")
		case "":
			if len(a.Token) > 0 {
				return a.Token, nil
			}
			fallthrough
		default:
			return "", errors.New("GitHub sign-in failed. Check the app settings and try again")
		}
	}
}
