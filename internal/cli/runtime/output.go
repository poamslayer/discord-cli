package cliruntime

import (
	"strings"

	"github.com/poamslayer/discord-cli/internal/term"
)

// The four values --format accepts. json is an alias of the older --json
// flag; the tool never distinguishes how JSON was asked for.
const (
	formatHuman   = "human"
	formatJSON    = "json"
	formatCompact = "compact"
	formatTSV     = "tsv"
)

// resolveFormat reconciles --format with --json into the three booleans the
// commands read (a.Options.JSON, a.Options.Compact, a.Options.TSV), or fails with
// a usage error when the two disagree.
func (a *Invocation) resolveFormat() error {
	raw := strings.ToLower(strings.TrimSpace(a.Options.format))
	if raw == "" {
		// --json with no --format is the same as --format=json. An agent
		// that asked for nothing gets the lean formats: compact for message
		// commands, tsv for list commands; every other command reads
		// neither and prints its usual output.
		if !a.Options.JSON && isAgent(a.Env.Getenv) {
			a.Options.Agent, a.Options.Compact, a.Options.TSV = true, true, true
		}
		return nil
	}
	switch raw {
	case formatHuman:
		if a.Options.JSON {
			return UsageError("--json and --format=human disagree").
				WithHint("Drop --json, or use --format=json.")
		}
	case formatJSON:
		a.Options.JSON = true
	case formatCompact:
		if a.Options.JSON {
			return UsageError("--json and --format=compact disagree").
				WithHint("Drop --json, or use --format=json.")
		}
		a.Options.Compact = true
	case formatTSV:
		if a.Options.JSON {
			return UsageError("--json and --format=tsv disagree").
				WithHint("Drop --json, or use --format=json.")
		}
		a.Options.TSV = true
	default:
		return UsageError("--format must be one of human, json, compact, tsv (got %q)", a.Options.format)
	}
	return nil
}

// WriteTable renders rows as a human table, or as --format=tsv when asked:
// the same columns, tab-separated, with a header row --no-header
// suppresses. Every list command builds its columns and rows once and ends
// with this, so the renderer is the only thing that changes with --format.
func (a *Invocation) WriteTable(cols []term.Column, rows [][]string) {
	if a.Options.TSV {
		term.TSV(a.Env.Stdout, cols, rows, a.Options.NoHeader)
		return
	}
	term.Table(a.Env.Stdout, a.Style, cols, rows)
}

// WriteJSON encodes the command result on stdout.
func (a *Invocation) WriteJSON(value any) error {
	return term.WriteJSON(a.Env.Stdout, value)
}
