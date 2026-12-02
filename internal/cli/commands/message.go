package commands

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/poamslayer/discord-cli/internal/cli/runtime"
	"github.com/poamslayer/discord-cli/internal/discord"
	"github.com/poamslayer/discord-cli/internal/export"
	"github.com/poamslayer/discord-cli/internal/resolve"
	"github.com/poamslayer/discord-cli/internal/search"
)

// messageReadJSON is the JSON document a message read emits: the compact
// messages, the guild and channel they came from, and where they were read.
type messageReadJSON struct {
	Guild    *namedJSON           `json:"guild,omitempty"`
	Channel  namedJSON            `json:"channel"`
	Source   string               `json:"source"` // export or discord
	File     string               `json:"file,omitempty"`
	Messages []compactMessageJSON `json:"messages"`
}

func (a *commandSet) messageCommands() []*cobra.Command {
	var (
		guild, channel string
		around         int
	)
	read := &cobra.Command{
		Use:   "read <id>",
		Short: "Print one message by id, with the messages around it",
		Long: `Print one message by its id, the id that 'discord export search' and
'discord guild search' return for every match.

The id is looked up in the search index first, so a message that is already
in an export is read from disk with no network call, whichever guild, DM,
or channel it belongs to. When no export holds it, --channel says where to
fetch it from; without --channel there is nothing to ask Discord for and
the command exits 4.

--context N also prints the N messages either side of it, oldest first,
with the message asked for marked by a leading > (in JSON, by "match":
true). At the start or end of a channel there are fewer, and that is all
you get.`,
		Example: `  discord message read 1542961568172740660
  discord message read 1542961568172740660 --context 5
  discord message read 1542961568172740660 --context 5 --json
  discord message read 1542961568172740660 --channel general`,
		Args: exactOnePositional("message id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.messageRead(cmd, args[0], guild, channel, around)
		},
	}
	addGuildFlag(read, &guild)
	read.Flags().StringVar(&channel, "channel", "", "channel to fetch from when no export holds the message (a channel name needs the guild; a thread or DM is given by id)")
	read.Flags().IntVar(&around, "context", 0, "also show this many messages either side of the message")
	return []*cobra.Command{read}
}

func (a *commandSet) messageRead(cmd *cobra.Command, id, guildFlag, channelFlag string, n int) error {
	if n < 0 {
		return cliruntime.UsageError("--context cannot be negative")
	}
	if !resolve.IsID(id) {
		return cliruntime.UsageError("%q is not a message id", id).
			WithHint("Message ids are numeric. Every match from 'discord export search' and 'discord guild search' carries one.")
	}
	if loc := a.locateMessage(id); loc != nil {
		return a.messageFromExport(loc, id, n)
	}
	return a.messageFromDiscord(cmd.Context(), id, guildFlag, channelFlag, n)
}

// locateMessage finds the export holding a message id: through the search
// index when it covers every export on disk, and by reading the exports
// otherwise, the way local search degrades. nil means no export holds it.
func (a *commandSet) locateMessage(id string) *search.Location {
	items := a.allExports()
	if len(items) == 0 {
		return nil
	}
	if ix := a.localIndex(); ix != nil {
		defer ix.Close()
		loc, err := ix.Locate(id)
		if err == nil {
			return loc
		}
		a.Notice("Search index failed (%v); scanning exports instead. Run 'discord cache rebuild' to repair it.", err)
	}
	return search.ScanLocate(items, id)
}

// messageFromExport reads the message and its neighbours out of the export
// that holds it. Exports store messages oldest first, so the window is a
// slice of the file.
func (a *commandSet) messageFromExport(loc *search.Location, id string, n int) error {
	h, raws, err := export.Read(loc.File)
	if err != nil {
		return cliruntime.Errorf(cliruntime.ExitUnexpected, "reading %s: %v", a.shortPath(loc.File), err)
	}
	at := -1
	for i, raw := range raws {
		if storedMessageID(raw) == id {
			at = i
			break
		}
	}
	if at < 0 {
		return cliruntime.Errorf(cliruntime.ExitNotFound, "message %s is no longer in %s", id, a.shortPath(loc.File)).
			WithHint("The export changed after it was indexed. Run 'discord cache rebuild' and try again.")
	}
	lo, hi := max(at-n, 0), min(at+n, len(raws)-1)
	var ms []discord.Message
	for _, raw := range raws[lo : hi+1] {
		if m, ok := storedMessage(h.Dialect, raw); ok {
			ms = append(ms, m)
		}
	}
	out := messageReadJSON{
		Channel: namedJSON{ID: loc.ChannelID, Name: loc.ChannelName},
		Source:  "export",
		File:    loc.File,
	}
	if loc.GuildID != "" {
		out.Guild = &namedJSON{ID: loc.GuildID, Name: loc.GuildName}
	}
	if h.Dialect == export.Native {
		// Only native exports record the channel type as a number.
		out.Channel.Type = intPtr(h.Channel.Type)
	}
	a.noticeExportSource(loc.File, h)
	return a.writeMessageRead(out, ms, id)
}

// noticeExportSource prints where a message read from an export came from.
// A native export's DateRange.Before is the newest message it actually
// stores, so the note can say how far it covers. A legacy export's
// DateRange.Before is the date range DiscordChatExporter was asked for,
// not necessarily what it stored, so it is never quoted here; the same
// wording covers a native export with no date range at all, rather than
// rendering shortDate's "-" inside the sentence.
func (a *commandSet) noticeExportSource(file string, h *export.Header) {
	if h.Dialect == export.Native && h.DateRange.Before != nil {
		a.Notice("Read from the export at %s, which covers messages up to %s. Newer messages are not in it.", a.shortPath(file), shortDate(h.DateRange.Before))
		return
	}
	a.Notice("Read from the export at %s. It may not hold newer messages.", a.shortPath(file))
}

// messageFromDiscord fetches the message and its neighbours from Discord,
// which needs the channel: a message id alone is not an address there.
func (a *commandSet) messageFromDiscord(ctx context.Context, id, guildFlag, channelFlag string, n int) error {
	if channelFlag == "" {
		return cliruntime.Errorf(cliruntime.ExitNotFound, "message %s is in no export on disk, and no channel was given", id).
			WithHint("Name the channel with --channel <name or id>, or export the channel it is in with 'discord channel export <channel>' and read it again.")
	}
	want := 2*n + 1
	if want > discord.MessagePage {
		return cliruntime.UsageError("--context above %d needs the message to be in an export; Discord returns at most %d messages around one", (discord.MessagePage-1)/2, discord.MessagePage).
			WithHint("Run 'discord channel export %s' once, then read the message again.", channelFlag)
	}
	if want < 3 {
		// Discord's around wants room either side of the message; the window
		// is cut back to what was asked for below.
		want = 3
	}
	out := messageReadJSON{Source: "discord"}
	channelID := channelFlag
	if resolve.IsID(channelFlag) {
		// An id is an address on its own, so a channel in any guild, and a
		// DM, is readable without naming a guild. Only the id is known.
		out.Channel = namedJSON{ID: channelFlag}
	} else {
		input, err := a.guildArg(guildFlag)
		if err != nil {
			return err
		}
		g, err := a.resolveGuild(ctx, input)
		if err != nil {
			return err
		}
		ch, err := a.resolveChannel(ctx, g.ID, channelFlag, false)
		if err != nil {
			return err
		}
		channelID = ch.ID
		out.Guild = &namedJSON{ID: g.ID, Name: g.Name}
		out.Channel = namedJSON{ID: ch.ID, Name: ch.Name, Type: intPtr(ch.Type)}
	}
	c, _, err := a.Client()
	if err != nil {
		return err
	}
	page, err := c.Messages(ctx, channelID, want, "", "", id)
	if err != nil {
		return err
	}
	// newest first -> oldest first
	for i, j := 0, len(page)-1; i < j; i, j = i+1, j-1 {
		page[i], page[j] = page[j], page[i]
	}
	at := -1
	for i, m := range page {
		if m.ID == id {
			at = i
			break
		}
	}
	if at < 0 {
		return cliruntime.Errorf(cliruntime.ExitNotFound, "message %s is not in channel %s", id, channelFlag).
			WithHint("Check the id and the channel; the account can only read messages in channels it can see.")
	}
	lo, hi := max(at-n, 0), min(at+n, len(page)-1)
	a.Notice("Fetched from Discord.")
	return a.writeMessageRead(out, page[lo:hi+1], id)
}

// writeMessageRead prints the window, marking the message that was asked
// for: a leading > on its timestamp line, or "match": true in JSON.
func (a *commandSet) writeMessageRead(out messageReadJSON, ms []discord.Message, id string) error {
	if a.Options.JSON {
		out.Messages = compactMessages(ms)
		for i := range out.Messages {
			if out.Messages[i].ID == id {
				out.Messages[i].Match = true
			}
		}
		return a.WriteJSON(out)
	}
	if a.Options.Compact {
		gslug := ""
		if out.Guild != nil {
			gslug = resolve.Key(out.Guild.Name)
		}
		cslug := out.Channel.ID
		if out.Channel.Name != "" {
			cslug = resolve.Key(out.Channel.Name)
		}
		rows := make([]compactRow, len(ms))
		for i, m := range ms {
			// An agent opens a message to read it, so the one it asked for
			// is never cut; the context around it stays at --width.
			rows[i] = compactRow{GuildSlug: gslug, ChannelSlug: cslug, ID: m.ID, Timestamp: m.Timestamp, Author: m.Author.DisplayName(), Content: m.Content, Full: a.Options.Agent && m.ID == id}
		}
		a.writeCompact(rows)
		return nil
	}
	mw := a.messageWriter()
	mw.mark = id
	mw.writeAll(ms)
	return nil
}
