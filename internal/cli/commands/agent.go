package commands

import "github.com/spf13/cobra"

// agentSearchLimit is the --limit search commands use for an agent when it
// does not pass one: enough to pick from, few enough that the agent reads
// every hit instead of paying for 25 it skims.
const agentSearchLimit = 10

// searchLimit is the limit a search runs with: the flag when given, and
// agentSearchLimit for an agent that left it unset.
func (a *commandSet) searchLimit(cmd *cobra.Command, limit int) int {
	if a.Options.Agent && !cmd.Flags().Changed("limit") {
		return agentSearchLimit
	}
	return limit
}

// agentHint tells an agent, on stderr, what it did not see and how to open
// a match, so stdout stays only the records.
func (a *commandSet) agentHint(shown, total int, open string) {
	if !a.Options.Agent {
		return
	}
	if total == 0 {
		a.Notice("0 matches.")
		return
	}
	more := ""
	if total > shown {
		more = "; raise --limit for more"
	}
	a.Notice("%d of %d matches shown%s. Open one in full: %s", shown, total, more, open)
}
