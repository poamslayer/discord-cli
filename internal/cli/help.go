package cli

import (
	_ "embed"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/poamslayer/discord-cli/internal/cli/commands"
	"github.com/poamslayer/discord-cli/internal/cli/runtime"
	"github.com/poamslayer/discord-cli/internal/term"
)

// RepoURL is where problems are reported.
const RepoURL = "https://github.com/poamslayer/discord-cli"

// skillMarkdown is the agent skill shipped inside the binary, printed by
// `discord help --skill` so it always matches the installed version.
//
//go:embed SKILL.md
var skillMarkdown string

// shortHelp is what a bare `discord` prints: concise, with examples.
func shortHelp(w io.Writer, style term.Style, groups []commands.Group) error {
	h := style.Bold
	var help strings.Builder
	help.WriteString(`discord reads your own Discord account from the terminal: guilds, channels,
DMs, live search, and local exports you can search without limits.

` + h("Usage:") + `
  discord <noun> <verb> [flags]

` + h("Nouns:") + `
`)
	for _, group := range groups {
		verbs := make([]string, 0, len(group.Verbs))
		for _, verb := range group.Verbs {
			verbs = append(verbs, verb.Name())
		}
		fmt.Fprintf(&help, "  %-9s %s\n", group.Name, strings.Join(verbs, ", "))
	}
	help.WriteString(`
` + h("Examples:") + `
  discord auth set
  discord config set default-guild "My Guild"
  discord channel read general --limit 10
  discord guild search "access control" --json
  discord message read 1542961568172740660 --context 5

Run 'discord --help' for every flag, or 'discord help <noun> [<verb>]'.
Report problems at ` + RepoURL + `
`)
	_, err := io.WriteString(w, help.String())
	return err
}

// helpCommand is Cobra's help command plus --skill, which prints the agent
// skill that ships inside the binary.
func helpCommand(root *cobra.Command) *cobra.Command {
	var skill bool
	c := &cobra.Command{
		Use:   "help [<noun> [<verb>]]",
		Short: "Help about any command, or the agent skill with --skill",
		Long: `Help about any command. With --skill, print the agent skill (a SKILL.md
that matches this version) so an agent can install it:

  mkdir -p ~/.claude/skills/discord-cli
  discord help --skill > ~/.claude/skills/discord-cli/SKILL.md`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if skill {
				if len(args) > 0 {
					return cliruntime.UsageError("--skill prints the whole skill and takes no command").WithHint("Run 'discord help --skill'.")
				}
				_, err := io.WriteString(cmd.OutOrStdout(), skillMarkdown)
				return err
			}
			target, _, err := root.Find(args)
			if err != nil || target == nil {
				return cliruntime.UsageError("unknown help topic %q", strings.Join(args, " ")).WithHint("Run 'discord help' for the command list.")
			}
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	}
	c.Flags().BoolVar(&skill, "skill", false, "print the agent skill (SKILL.md) for this version")
	return c
}
