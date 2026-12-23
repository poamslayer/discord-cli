package cliruntime

import (
	"context"
	"errors"
	"strings"

	"github.com/poamslayer/discord-cli/internal/discord"
	"github.com/poamslayer/discord-cli/internal/store"
)

// Paths resolves the run's directories from the environment.
func (a *Invocation) Paths() store.Paths {
	return store.PathsFromEnv(a.Env.Getenv)
}

// OAuthEnabled reports whether an explicit access token overrides legacy credentials.
func (a *Invocation) OAuthEnabled() bool {
	return strings.TrimSpace(a.Env.Getenv("DISCORD_OAUTH_TOKEN")) != ""
}

// token loads the user token, printing the one-line notice when it came from
// the environment.
func (a *Invocation) token() (string, store.TokenSource, error) {
	if a.OAuthEnabled() {
		return "Bearer " + strings.TrimSpace(a.Env.Getenv("DISCORD_OAUTH_TOKEN")), store.TokenFromOAuth, nil
	}
	tok, src, err := store.LoadToken(a.Paths(), a.Env.Getenv)
	if err != nil {
		if errors.Is(err, store.ErrNoToken) {
			return "", "", Errorf(ExitAuth, "no user token found").
				WithHint("Run 'discord auth set' to store one, or set DISCORD_TOKEN in the environment.")
		}
		return "", "", err
	}
	if src == store.TokenFromEnvironment {
		a.Notice("Using DISCORD_TOKEN from the environment; run 'discord auth set' to store it in a file only you can read.")
	}
	return tok, src, nil
}

// Client builds the Discord client for this run.
func (a *Invocation) Client() (*discord.Client, store.TokenSource, error) {
	if a.api != nil {
		return a.api, a.tokenSource, nil
	}
	tok, src, err := a.token()
	if err != nil {
		return nil, "", err
	}
	c := discord.New(a.Env.APIBaseURL, tok, discord.LocalTimezone(a.Env.Getenv), a.Options.Timeout, a.Env.Sleep)
	if a.Env.StderrIsTerminal {
		c.Notice = func(s string) { a.Notice("%s", s) }
	}
	a.api = c
	a.tokenSource = src
	return c, src, nil
}

func (a *Invocation) mapRequestError(err error) error {
	var se *discord.StatusError
	if errors.As(err, &se) {
		if a.tokenSource == store.TokenFromOAuth && se.Status == 403 {
			return Errorf(ExitAuth, "Discord denied OAuth access to %s (403 Forbidden)", se.Path).
				WithHint("Check the identify and guilds scopes and the permissions for this endpoint.")
		}
		if se.Status == 401 {
			source := "DISCORD_TOKEN"
			switch a.tokenSource {
			case store.TokenFromOAuth:
				source = "DISCORD_OAUTH_TOKEN"
			case store.TokenFromFile:
				source = "saved token file"
			case store.TokenFromEnvironment:
				if store.HasTokenFile(a.Paths()) {
					source += " (overrides the saved token file)"
				}
			}
			return Errorf(ExitAuth, "Discord rejected %s on %s (401 Unauthorized)", source, se.Path).
				WithHint("Signing in to the Discord app does not update CLI credentials.")
		}
	}
	return MapAPIError(err)
}

// MapAPIError turns a client error into an ExitError with the right code.
func MapAPIError(err error) error {
	if err == nil {
		return nil
	}
	var ee *ExitError
	if errors.As(err, &ee) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, discord.ErrBotToken) {
		return Errorf(ExitAuth, "%s", err.Error()).WithHint("Store the token of your own account with 'discord auth set'.")
	}
	if errors.Is(err, discord.ErrRateLimitExhausted) {
		return Errorf(ExitRateLimited, "Discord kept rate limiting this request; gave up after %d attempts", discord.MaxAttempts).
			WithHint("Wait a minute before trying again, and lower --concurrency for exports.")
	}
	var te *discord.TimeoutError
	if errors.As(err, &te) {
		return Errorf(ExitUnexpected, "%s", te.Error()).WithHint("Raise the limit with --timeout, for example --timeout 2m.")
	}
	var se *discord.StatusError
	if errors.As(err, &se) {
		switch se.Status {
		case 401:
			return Errorf(ExitAuth, "Discord rejected the token (401 Unauthorized)").
				WithHint("Signing in to the Discord app does not update CLI credentials.")
		case 403:
			if se.Path == "/users/@me" {
				return Errorf(ExitAuth, "Discord refused the token (403 Forbidden): %s", se.Message).
					WithHint("Run 'discord auth set' with a fresh user token.")
			}
			return Errorf(ExitNotFound, "the account cannot see this (403 Forbidden): %s", se.Message).
				WithHint("Check the name or id; the channel may be private to you.")
		case 404:
			return Errorf(ExitNotFound, "Discord has no such resource (404): %s", se.Message)
		}
		return Errorf(ExitUnexpected, "%s", se.Error())
	}
	return err
}
