// Package cli connects the command tree to the per-invocation runtime.
package cli

import (
	"context"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/poamslayer/discord-cli/internal/cli/commands"
	"github.com/poamslayer/discord-cli/internal/cli/runtime"
)

// Env contains the process inputs and outputs supplied by the entry point.
type Env = cliruntime.Env

// Run executes the tool with the given environment and returns the exit code.
func Run(ctx context.Context, env Env) int {
	invocation := cliruntime.NewInvocation(env)
	root := rootCommand(invocation)
	root.SetArgs(env.Args)
	return invocation.Finish(root.ExecuteContext(ctx))
}

func rootCommand(invocation *cliruntime.Invocation) *cobra.Command {
	groups := commands.Groups(invocation)
	root := &cobra.Command{
		Use:   "discord",
		Short: "Read, search, and export your own Discord account from the terminal",
		Long: `discord reads your own Discord account from the terminal: guilds, channels,
DMs, live search, and local exports you can search without limits.

Commands are noun then verb: discord <noun> <verb> [flags]. Every command
accepts --format: human (default), json (same as --json), compact (one
message per line, for channel read, dm read, export search, guild search,
and message read), or tsv (for guild list, channel list, dm list, export
list, and cache status). Progress and errors always go to stderr.

Exit codes: 0 success, 1 unexpected error, 2 usage error, 3 authentication
failed, 4 guild, channel, DM, or message not found, 5 no exports found, 6 rate limit
exhausted.

Report problems at ` + RepoURL,
		Example: `  discord auth set
  discord config set default-guild "My Guild"
  discord guild list
  discord channel read general --limit 10
  discord guild search "access control" --json
  discord message read 1542961568172740660 --context 5
  discord guild export --threads
  discord export search "policy" --all --author kyle`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       versionString(invocation.Env.Version),
		RunE: func(cmd *cobra.Command, args []string) error {
			return shortHelp(cmd.OutOrStdout(), invocation.Style, groups)
		},
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return invocation.Prepare()
		},
	}
	root.SetIn(invocation.Env.Stdin)
	root.SetOut(invocation.Env.Stdout)
	root.SetErr(invocation.Env.Stderr)
	root.SetVersionTemplate(`{{.Version}}` + "\n")
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return cliruntime.UsageError("%s", err.Error()).WithHint("Run '%s --help' for usage.", cmd.CommandPath())
	})
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpCommand(helpCommand(root))

	invocation.RegisterFlags(root)
	for _, group := range groups {
		root.AddCommand(group.Command())
	}
	return root
}

func versionString(version string) string {
	s := "discord version " + version
	if bi, ok := debug.ReadBuildInfo(); ok {
		if version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			s = "discord version " + bi.Main.Version
		}
		s += "\n" + bi.GoVersion
		var rev, modified string
		for _, kv := range bi.Settings {
			switch kv.Key {
			case "vcs.revision":
				rev = kv.Value
			case "vcs.modified":
				modified = kv.Value
			}
		}
		if rev != "" {
			if len(rev) > 12 {
				rev = rev[:12]
			}
			s += " " + rev
			if modified == "true" {
				s += " (modified)"
			}
		}
	}
	return s
}
