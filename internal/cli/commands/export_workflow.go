package commands

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/poamslayer/discord-cli/internal/discord"
	"github.com/poamslayer/discord-cli/internal/export"
)

// exportResultJSON is the JSON for one exported channel, thread, or DM.
type exportResultJSON struct {
	Guild        namedJSON          `json:"guild"`
	Channel      namedJSON          `json:"channel"`
	Path         string             `json:"path"`
	Status       string             `json:"status"`
	MessageCount int                `json:"message_count"`
	NewMessages  int                `json:"new_messages"`
	Error        string             `json:"error,omitempty"`
	Threads      []exportResultJSON `json:"threads,omitempty"` // channel export --threads
}

func toExportResultJSON(g discord.Guild, ch discord.Channel, res export.Result) exportResultJSON {
	return exportResultJSON{
		Guild:        namedJSON{ID: g.ID, Name: g.Name},
		Channel:      namedJSON{ID: ch.ID, Name: ch.Name, Type: intPtr(ch.Type)},
		Path:         res.Path,
		Status:       string(res.Status),
		MessageCount: res.MessageCount,
		NewMessages:  res.NewMessages,
	}
}

// exportRunner builds the export runner for this run.
func (a *commandSet) exportRunner(full bool) (*export.Runner, error) {
	c, _, err := a.Client()
	if err != nil {
		return nil, err
	}
	if a.metaStore == nil {
		a.metaStore = export.NewMetaStore(a.Env.Now)
	}
	return &export.Runner{
		Client:    c,
		Locations: a.Paths().ReadLocations(),
		Meta:      a.metaStore,
		Full:      full,
	}, nil
}

// channelTarget says where a channel's or thread's export goes.
func (a *commandSet) channelTarget(g discord.Guild, ch discord.Channel, parent *discord.Channel) export.Target {
	guildDir := filepath.Join(a.Paths().ExportsDir(), export.GuildDirName(g.Name))
	dir := guildDir
	if discord.IsThread(ch.Type) && parent != nil {
		dir = filepath.Join(guildDir, "threads", export.GuildDirName(parent.Name))
	}
	return export.Target{
		Guild:   export.Guild{ID: g.ID, Name: g.Name},
		Channel: export.Channel{ID: ch.ID, Name: ch.Name, Type: ch.Type},
		Dir:     dir,
		MetaDir: guildDir,
	}
}

// exportOne runs one export and reports it.
func (a *commandSet) exportOne(ctx context.Context, runner *export.Runner, t export.Target, progressName string) (export.Result, error) {
	a.setupExportProgress(runner, map[string]string{t.Channel.ID: progressName})
	res, err := runner.Run(ctx, t)
	if a.Env.StderrIsTerminal {
		fmt.Fprint(a.Env.Stderr, "\r\033[K")
	}
	return res, err
}

func (a *commandSet) printExportResult(g discord.Guild, ch discord.Channel, res export.Result) error {
	if a.Options.JSON {
		return a.WriteJSON(toExportResultJSON(g, ch, res))
	}
	fmt.Fprintln(a.Env.Stdout, a.exportLine(ch.Name, res))
	return nil
}

func (a *commandSet) exportLine(name string, res export.Result) string {
	switch res.Status {
	case export.StatusUpToDate:
		return fmt.Sprintf("#%s: up to date (%d messages)  %s", name, res.MessageCount, a.Style.Dim(res.Path))
	case export.StatusFailed:
		return fmt.Sprintf("#%s: %s", name, a.Style.Red("failed"))
	}
	return fmt.Sprintf("#%s: %d messages (%d new)  %s", name, res.MessageCount, res.NewMessages, a.Style.Dim(res.Path))
}

func (a *commandSet) channelExport(cmd *cobra.Command, guildFlag, channelInput string, withThreads, full bool) error {
	ctx := cmd.Context()
	input, err := a.guildArg(guildFlag)
	if err != nil {
		return err
	}
	g, err := a.resolveGuild(ctx, input)
	if err != nil {
		return err
	}
	ch, err := a.resolveChannel(ctx, g.ID, channelInput, withThreads)
	if err != nil {
		return err
	}
	var parent *discord.Channel
	if discord.IsThread(ch.Type) {
		chs, err := a.channels(ctx, g.ID)
		if err != nil {
			return err
		}
		for i := range chs {
			if chs[i].ID == ch.ParentID {
				parent = &chs[i]
			}
		}
		if parent == nil {
			parent = &discord.Channel{ID: ch.ParentID, Name: ch.ParentID}
		}
	}
	runner, err := a.exportRunner(full)
	if err != nil {
		return err
	}
	res, err := a.exportOne(ctx, runner, a.channelTarget(g, ch, parent), ch.Name)
	if err != nil {
		return err
	}
	out := toExportResultJSON(g, ch, res)
	wrote := res.Status == export.StatusExported

	// With --threads, a channel's own threads are exported too.
	if withThreads && !discord.IsThread(ch.Type) {
		c, _, err := a.Client()
		if err != nil {
			return err
		}
		threads, err := c.Threads(ctx, ch.ID)
		if err != nil {
			return err
		}
		for _, t := range threads {
			tres, err := a.exportOne(ctx, runner, a.channelTarget(g, t, &ch), t.Name)
			if err != nil {
				return err
			}
			wrote = wrote || tres.Status == export.StatusExported
			out.Threads = append(out.Threads, toExportResultJSON(g, t, tres))
		}
	}
	if wrote {
		a.updateIndex()
	}
	if a.Options.JSON {
		return a.WriteJSON(out)
	}
	fmt.Fprintln(a.Env.Stdout, a.exportLine(ch.Name, res))
	for _, t := range out.Threads {
		fmt.Fprintln(a.Env.Stdout, "  "+a.exportLine(t.Channel.Name, export.Result{Path: t.Path, Status: export.Status(t.Status), MessageCount: t.MessageCount, NewMessages: t.NewMessages}))
	}
	return nil
}

// dmTarget says where a DM's export goes: the dm directory beside the
// guild directories, with the tool's own guild values.
func (a *commandSet) dmTarget(d discord.DMChannel) export.Target {
	dir := filepath.Join(a.Paths().ExportsDir(), export.DMDirName)
	return export.Target{
		Guild:   export.Guild{ID: export.DMGuildID, Name: export.DMGuildName},
		Channel: export.Channel{ID: d.ID, Name: d.DisplayName(), Type: d.Type},
		Dir:     dir,
		MetaDir: dir,
	}
}

func (a *commandSet) dmExport(cmd *cobra.Command, input string, full bool) error {
	ctx := cmd.Context()
	d, err := a.resolveDM(ctx, input)
	if err != nil {
		return err
	}
	runner, err := a.exportRunner(full)
	if err != nil {
		return err
	}
	res, err := a.exportOne(ctx, runner, a.dmTarget(d), d.DisplayName())
	if err != nil {
		return err
	}
	if res.Status == export.StatusExported {
		a.updateIndex()
	}
	g := discord.Guild{ID: export.DMGuildID, Name: export.DMGuildName}
	ch := discord.Channel{ID: d.ID, Name: d.DisplayName(), Type: d.Type}
	return a.printExportResult(g, ch, res)
}
