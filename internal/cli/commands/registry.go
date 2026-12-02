// Package commands registers the Discord resources and local workflows.
package commands

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/poamslayer/discord-cli/internal/cli/runtime"
	"github.com/poamslayer/discord-cli/internal/export"
)

// commandSet holds execution state shared by command workflows in one invocation.
type commandSet struct {
	*cliruntime.Invocation

	metaStore     *export.MetaStore
	exportsOnDisk []export.Item
}

// Group describes a top-level command and its ordered verbs.
type Group struct {
	Name    string
	Summary string
	Verbs   []*cobra.Command
}

// Groups builds the registry used for dispatch and the concise root help.
func Groups(invocation *cliruntime.Invocation) []Group {
	a := &commandSet{Invocation: invocation}
	return []Group{
		{"guild", "List, show, search, and export guilds", a.guildCommands()},
		{"channel", "List, read, and export channels and threads", a.channelCommands()},
		{"dm", "List, read, search, and export direct messages", a.dmCommands()},
		{"message", "Read one message by id, with the messages around it", a.messageCommands()},
		{"export", "List and search the exports on disk", []*cobra.Command{a.exportListCommand(), a.exportSearchCommand()}},
		{"auth", "Store and check the user token", a.authCommands()},
		{"config", "Set and get configuration such as the default guild", a.configCommands()},
		{"cache", "Inspect, rebuild, and clear the lookup cache and search index", a.cacheCommands()},
	}
}

// Command builds a command that groups verbs; on its own it prints help, and an
// unknown verb gets a suggestion.
func (g Group) Command() *cobra.Command {
	c := &cobra.Command{
		Use:   g.Name,
		Short: g.Summary,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return nil
			}
			return unknownVerb(cmd, args[0])
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	c.AddCommand(g.Verbs...)
	return c
}

// exactOnePositional validates the single positional every command with a
// primary object takes, with a usage error naming it.
func exactOnePositional(name string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		switch len(args) {
		case 1:
			return nil
		case 0:
			return cliruntime.UsageError("missing the %s argument", name).WithHint("Usage: %s", cmd.UseLine())
		default:
			return cliruntime.UsageError("too many arguments: %s", strings.Join(args, " ")).WithHint("Usage: %s", cmd.UseLine())
		}
	}
}

func unknownVerb(cmd *cobra.Command, verb string) error {
	msg := fmt.Sprintf("unknown command %q for %q", verb, cmd.CommandPath())
	if s := cmd.SuggestionsFor(verb); len(s) > 0 {
		msg += "\n\nDid you mean this?\n\t" + strings.Join(s, "\n\t")
	}
	return cliruntime.UsageError("%s", msg).WithHint("Run '%s --help' for the verbs it accepts.", cmd.CommandPath())
}
