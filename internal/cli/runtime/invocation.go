// Package cliruntime provides the CLI services shared by command modules.
package cliruntime

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/poamslayer/discord-cli/internal/discord"
	"github.com/poamslayer/discord-cli/internal/store"
	"github.com/poamslayer/discord-cli/internal/term"
)

// Options holds global flags and the output choices resolved from them.
type Options struct {
	JSON     bool
	format   string // raw --format value, before validation against --json
	Compact  bool   // resolved: --format=compact
	TSV      bool   // resolved: --format=tsv
	Agent    bool   // resolved: an agent runs the tool and chose no format
	Width    int    // --width: compact content truncation, 0 disables it
	NoHeader bool   // --no-header: suppress the tsv header row
	NoCache  bool
	Timeout  time.Duration
	noColor  bool
}

// Invocation holds the environment, options, and lazy API client for one run.
type Invocation struct {
	Env     Env
	Options Options
	Style   term.Style

	started     bool // distinguishes command failures from parsing failures
	api         *discord.Client
	tokenSource store.TokenSource
}

// NewInvocation prepares the environment for one CLI run.
func NewInvocation(env Env) *Invocation {
	env.defaults()
	return &Invocation{Env: env}
}

// RegisterFlags adds the flags shared by all commands to root.
func (a *Invocation) RegisterFlags(root *cobra.Command) {
	pf := root.PersistentFlags()
	pf.BoolVar(&a.Options.JSON, "json", false, "emit JSON on stdout instead of human output (same as --format=json)")
	pf.StringVar(&a.Options.format, "format", "", "output format: human (default), json (same as --json), compact (one record per line, for message commands), tsv (for list commands)")
	pf.IntVar(&a.Options.Width, "width", 200, "truncate --format=compact content to this many characters, 0 disables it")
	pf.BoolVar(&a.Options.NoHeader, "no-header", false, "suppress the header row in --format=tsv")
	pf.BoolVar(&a.Options.NoCache, "no-cache", false, "bypass the lookup cache of guilds, channels, and DMs")
	pf.DurationVar(&a.Options.Timeout, "timeout", 30*time.Second, "per-request timeout for Discord (e.g. 45s, 2m)")
	pf.BoolVar(&a.Options.noColor, "no-color", false, "disable colour even on a terminal")
}

// Prepare resolves output settings after Cobra parses the flags.
func (a *Invocation) Prepare() error {
	a.started = true
	a.Style = term.Style{Enabled: term.ColorEnabled(a.Env.StdoutIsTerminal, a.Env.Getenv, a.Options.noColor)}
	return a.resolveFormat()
}

// Notice writes a line of diagnostics to stderr.
func (a *Invocation) Notice(format string, args ...any) {
	fmt.Fprintf(a.Env.Stderr, format+"\n", args...)
}
