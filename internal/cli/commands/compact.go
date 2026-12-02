package commands

import (
	"fmt"
	"strings"
	"time"

	"github.com/poamslayer/discord-cli/internal/discord"
)

// compactRow is one message rendered by --format=compact:
// guild-slug/channel-slug:message-id:timestamp:author: content
type compactRow struct {
	GuildSlug   string
	ChannelSlug string
	ID          string
	Timestamp   string // the raw timestamp, as Discord or an export stored it
	Author      string
	Content     string
	Full        bool // print the content whole, whatever --width says
}

// writeCompact prints one line per row. The timestamp is normalised to UTC
// RFC 3339 at second precision (compactTimestamp); content is flattened to
// one line and truncated to --width (0 disables truncation) with a
// trailing ellipsis, the same way discord.Truncate marks every other
// truncation in this tool.
func (a *commandSet) writeCompact(rows []compactRow) {
	w := a.Env.Stdout
	for _, r := range rows {
		content := flattenContent(r.Content)
		if a.Options.Width > 0 && !r.Full {
			content = discord.Truncate(content, a.Options.Width)
		}
		fmt.Fprintf(w, "%s/%s:%s:%s:%s: %s\n", r.GuildSlug, r.ChannelSlug, r.ID, compactTimestamp(r.Timestamp), r.Author, content)
	}
}

// compactTimestamp renders a message timestamp as UTC RFC 3339 at second
// precision, so it ends in Z: 2026-08-28T18:18:24Z, not the sub-second,
// numeric-offset form Discord and exports store it in. A timestamp that
// cannot be parsed is passed through unchanged rather than dropping the
// record over it.
func compactTimestamp(raw string) string {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return raw
	}
	return t.UTC().Format(time.RFC3339)
}

// flattenContent puts message content on one line: newlines become the two
// characters \n, tabs become \t, so the compact record they sit in stays
// exactly one line and stays parseable.
func flattenContent(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\t", `\t`)
	return s
}
