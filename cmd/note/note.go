package note

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/iswalle/getnote-cli/internal/client"
	"github.com/iswalle/getnote-cli/internal/ui"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
)

// NewNoteCmd returns the note command (detail + update + delete).
func NewNoteCmd() *cobra.Command {
	var field, include string

	cmd := &cobra.Command{
		Use:   "note <id>",
		Short: "查看笔记详情 / Show note details",
		Args:  cobra.ExactArgs(1),
		Example: `  getnote note 1234567890
  getnote note 1234567890 --field content
  getnote note 1234567890 --field url`,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := client.New("")
			resp, err := c.NoteGetWithInclude(args[0], include)
			if err != nil {
				return err
			}

			// --field: output single field as plain text
			if field != "" {
				return printField(resp.Data.Note, field)
			}

			if outputFormat(cmd) == "json" {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(resp)
			}

			if resp.Data.Partial || len(resp.Data.Warnings) > 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "Partial note: some related data is unavailable.")
				for _, warning := range resp.Data.Warnings {
					fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s\n", warning)
				}
			}
			n := resp.Data.Note
			table := tablewriter.NewWriter(cmd.OutOrStdout())
			table.SetHeader([]string{"Field", "Value"})
			table.SetBorder(false)
			table.SetAutoWrapText(false)
			table.Append([]string{"ID", ui.NoteID(n.NoteID, n.ID)})
			if n.NoteURL != "" {
				table.Append([]string{"Note URL", n.NoteURL})
			}
			table.Append([]string{"Title", n.TitleWithGeneration(n.DisplayName())})
			if notice := n.GenerationNotice(); notice != "" {
				table.Append([]string{"Generation", n.GenerationStatus + "（" + notice + "，正文可能为空或不完整，稍后再读详情）"})
			}
			table.Append([]string{"Type", n.NoteType})
			table.Append([]string{"Created", n.CreatedAt})
			table.Append([]string{"Updated", n.UpdatedAt})
			if n.WebPage != nil && n.WebPage.URL != "" {
				table.Append([]string{"URL", n.WebPage.URL})
			}
			if n.WebPage != nil && n.WebPage.Excerpt != "" {
				table.Append([]string{"Excerpt", ui.Truncate(n.WebPage.Excerpt, 120)})
			}
			if n.NoteType == "ref" {
				if n.ContentState == nil || n.ContentState.Content != "omitted" {
					table.Append([]string{"Comment", n.Content})
				}
				if n.ContentState == nil || n.ContentState.RefContent != "omitted" {
					table.Append([]string{"Quote", n.RefContent})
				}
			} else if n.Content != "" {
				table.Append([]string{"Content", ui.Truncate(n.Content, 200)})
			}
			if n.Preview != nil {
				table.Append([]string{"Preview (" + n.Preview.Source + ")", n.Preview.Text})
			}
			if n.ContentState != nil {
				table.Append([]string{"Content state", n.ContentState.Content + " / quote: " + n.ContentState.RefContent})
			}
			if n.Source != "" {
				table.Append([]string{"Source", n.Source})
			}
			if n.ChildrenCount != 0 {
				table.Append([]string{"Children", fmt.Sprintf("%d", n.ChildrenCount)})
			}
			if tags := n.TagNames(); len(tags) > 0 {
				table.Append([]string{"Tags", strings.Join(tags, ", ")})
			}
			table.Render()
			return nil
		},
	}

	cmd.Flags().StringVar(&include, "include", "", client.NoteIncludeHelp)
	cmd.Flags().StringVar(&field, "field", "", "Output a single field value (id, note_url, title, display_title, content, ref_content, type, created_at, updated_at, url, excerpt, web_content, audio_original, source, tags, version, generation_status)")
	cmd.AddCommand(newUpdateCmd())
	cmd.AddCommand(newAppendCmd())
	cmd.AddCommand(newDeleteCmd())
	cmd.AddCommand(newShareCmd())
	cmd.AddCommand(newOriginalCmd())
	cmd.AddCommand(newOutlineCmd())
	cmd.AddCommand(newSectionCmd())
	cmd.AddCommand(newTranscriptCmd())
	cmd.AddCommand(newAttachmentsCmd())
	cmd.AddCommand(newTimelineCmd())
	cmd.AddCommand(newChaptersCmd())
	cmd.AddCommand(newQuickNoteCmd())
	cmd.AddCommand(newTodosCmd())
	return cmd
}

func newChaptersCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "chapters <id>",
		Example: "  getnote note chapters 1920778814729839136 -o json",
		Short:   "读取章节时间线；与录音 moments、标记独立",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return err
			}
			return writeDetailResult(cmd, resp.Data.Note, "chapter_timeline", client.ChapterEndTimes(resp.Data.Note.ChapterTimeline))
		},
	}
}

func newTodosCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "todos <id>",
		Short:   "读取会议总结中的待办 / Read todos parsed from a meeting summary",
		Long:    "返回从会议总结中明确的待办章节按规则解析出的条目。结果会保留 source，未识别到明确章节时返回空列表，不使用模型猜测。",
		Example: "  getnote note todos 1896830231705320746",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return ui.FriendlyError(err)
			}
			return writeDetailResult(cmd, resp.Data.Note, "meeting_todos", resp.Data.Note.MeetingTodos)
		},
	}
}

func newOriginalCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "original <id>",
		Short:   "读取笔记原文 / Read the original note content",
		Long:    "按笔记类型返回真实原文：引用笔记返回被引原文，链接笔记返回网页原文，录音笔记返回转写原文，文字笔记返回正文。",
		Example: "  getnote note original 1896830231705320746",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return ui.FriendlyError(err)
			}
			n := resp.Data.Note
			var value, source string
			switch n.NoteType {
			case "ref":
				value, source = n.RefContent, "ref_content"
			case "plain_text":
				value, source = n.Content, "content"
			case "link":
				source = "web_page.content"
				if n.WebPage != nil {
					value = n.WebPage.Content
				}
			case "audio", "local_audio", "meeting", "recorder_audio", "recorder_flash_audio", "class_audio", "internal_record":
				source = "audio.original"
				if n.Audio != nil {
					value = n.Audio.Original
				}
			default:
				return fmt.Errorf("unsupported note type %q for original content", n.NoteType)
			}
			if value == "" {
				return fmt.Errorf("original content is not available for this note")
			}
			if outputFormat(cmd) == "json" {
				payload := map[string]interface{}{"success": true, "data": map[string]interface{}{"note_id": ui.NoteID(n.NoteID, n.ID), "title": n.Title, "original": value, "original_source": source}}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(payload)
			}
			fmt.Fprintln(cmd.OutOrStdout(), value)
			return nil
		},
	}
}

func newTranscriptCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "transcript <id>",
		Short:   "读取录音转写原文 / Read an audio-note transcript",
		Example: "  getnote note transcript 1896830231705320746",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return ui.FriendlyError(err)
			}
			if resp.Data.Note.Audio == nil || resp.Data.Note.Audio.Original == "" {
				return fmt.Errorf("audio transcript is not available for this note")
			}
			if outputFormat(cmd) == "json" {
				return writeDetailResult(cmd, resp.Data.Note, "transcript", resp.Data.Note.Audio.Original)
			}
			fmt.Fprintln(cmd.OutOrStdout(), resp.Data.Note.Audio.Original)
			return nil
		},
	}
}

func newAttachmentsCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "attachments <id>",
		Short:   "列出笔记附件 / List note attachments",
		Example: "  getnote note attachments 1896830231705320746",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return ui.FriendlyError(err)
			}
			return writeDetailResult(cmd, resp.Data.Note, "attachments", resp.Data.Note.Attachments)
		},
	}
}

func newTimelineCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "timeline <id>",
		Short:   "读取录音或会议时间线 / Read an audio or meeting timeline",
		Example: "  getnote note timeline 1896830231705320746",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return ui.FriendlyError(err)
			}
			if resp.Data.Note.Timeline == nil {
				return fmt.Errorf("timeline is not available for this note")
			}
			return writeDetailResult(cmd, resp.Data.Note, "timeline", resp.Data.Note.Timeline)
		},
	}
}

func newQuickNoteCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "quick-note <id>",
		Aliases: []string{"quick"},
		Short:   "读取录音快捷笔记 / Read a recording quick note",
		Example: "  getnote note quick-note 1896830231705320746",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := client.New("").NoteGet(args[0])
			if err != nil {
				return ui.FriendlyError(err)
			}
			if resp.Data.Note.QuickNote == "" {
				return fmt.Errorf("quick note is not available for this note")
			}
			if outputFormat(cmd) == "json" {
				return writeDetailResult(cmd, resp.Data.Note, "quick_note", resp.Data.Note.QuickNote)
			}
			fmt.Fprintln(cmd.OutOrStdout(), resp.Data.Note.QuickNote)
			return nil
		},
	}
}

func writeDetailResult(cmd *cobra.Command, note client.Note, key string, value interface{}) error {
	payload := map[string]interface{}{
		"success": true,
		"data": map[string]interface{}{
			"note_id": ui.NoteID(note.NoteID, note.ID),
			"title":   note.Title,
			key:       value,
		},
	}
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

// printField outputs a single field from a note as plain text.
func printField(n client.Note, field string) error {
	var val string
	switch field {
	case "id":
		val = ui.NoteID(n.NoteID, n.ID)
	case "note_url":
		val = n.NoteURL
	case "title":
		val = n.Title
	case "display_title":
		val = n.DisplayName()
	case "ref_content":
		if n.ContentState != nil && n.ContentState.RefContent != "full" {
			return fmt.Errorf("ref_content is %s; read the note detail", n.ContentState.RefContent)
		}
		val = n.RefContent
	case "content":
		if n.ContentState != nil && n.ContentState.Content != "full" {
			return fmt.Errorf("content is %s; read the note detail", n.ContentState.Content)
		}
		val = n.Content
	case "type":
		val = n.NoteType
	case "created_at":
		val = n.CreatedAt
	case "updated_at":
		val = n.UpdatedAt
	case "url":
		if n.WebPage != nil {
			val = n.WebPage.URL
		}
	case "excerpt":
		if n.WebPage != nil {
			val = n.WebPage.Excerpt
		}
	case "web_content":
		if n.WebPage != nil {
			val = n.WebPage.Content
		}
	case "audio_original":
		if n.Audio != nil {
			val = n.Audio.Original
		}
	case "source":
		val = n.Source
	case "tags":
		val = strings.Join(n.TagNames(), ", ")
	case "version":
		val = fmt.Sprint(n.Version)
	case "generation_status":
		val = n.GenerationStatus
	default:
		return fmt.Errorf("unknown field %q; valid: id, note_url, title, display_title, content, ref_content, type, created_at, updated_at, url, excerpt, web_content, audio_original, source, tags, version, generation_status", field)
	}
	if field != "generation_status" && n.GenerationNotice() != "" {
		fmt.Fprintf(os.Stderr, "warning: generation_status=%s; content may be empty or partial, re-read the note detail later\n", n.GenerationStatus)
	}
	fmt.Println(val)
	return nil
}

func newUpdateCmd() *cobra.Command {
	var title, content, tags string
	var yes bool

	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "更新笔记标题/内容/标签 / Update a note's title, content, or tags",
		Example: `  getnote note update 1896830231705320746 --title "新标题"
  getnote note update 1896830231705320746 --content "更新后的正文"
  getnote note update 1896830231705320746 --tag "工作,重点"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := client.NoteUpdateRequest{ID: args[0]}
			if title != "" {
				req.Title = title
			}
			if content != "" {
				req.Content = content
			}
			if tags != "" {
				req.Tags = strings.Split(tags, ",")
				for i := range req.Tags {
					req.Tags[i] = strings.TrimSpace(req.Tags[i])
				}
			}
			if req.Title == "" && req.Content == "" && req.Tags == nil {
				return fmt.Errorf("at least one of --title, --content, --tag is required")
			}
			if req.Content != "" || req.Tags != nil {
				approved, err := ui.ConfirmDestructive(cmd, yes, "This replaces existing note content or all tags. Continue?")
				if err != nil {
					return err
				}
				if !approved {
					fmt.Fprintln(cmd.OutOrStdout(), "Cancelled.")
					return nil
				}
			}

			c := client.New("")
			resp, err := c.NoteUpdate(req)
			if err != nil {
				return err
			}

			if outputFormat(cmd) == "json" {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(resp)
			}
			if !resp.Success {
				msg := "unknown error"
				if resp.Error != nil {
					msg = resp.Error.Message
				}
				return fmt.Errorf("API error: %s", msg)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "✓ Note updated.")
			return nil
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "New title")
	cmd.Flags().StringVar(&content, "content", "", "New content (plain_text notes only)")
	cmd.Flags().StringVar(&tags, "tag", "", "Tags (comma-separated, replaces existing)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Confirm replacing content or all tags without prompting")
	return cmd
}

func newDeleteCmd() *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "删除笔记（移入回收站）/ Delete a note (moves to trash)",
		Example: `  getnote note delete 1896830231705320746
  getnote note delete 1896830231705320746 --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			approved, err := ui.ConfirmDestructive(cmd, yes, fmt.Sprintf("Delete note %s?", args[0]))
			if err != nil {
				return err
			}
			if !approved {
				fmt.Fprintln(cmd.OutOrStdout(), "Cancelled.")
				return nil
			}

			c := client.New("")
			resp, err := c.NoteDelete(args[0])
			if err != nil {
				return err
			}
			if outputFormat(cmd) == "json" {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(resp)
			}
			if !resp.Success {
				msg := "unknown error"
				if resp.Error != nil {
					msg = resp.Error.Message
				}
				return fmt.Errorf("API error: %s", msg)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "✓ Note moved to trash.")
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Skip confirmation prompt")
	return cmd
}

func newShareCmd() *cobra.Command {
	var excludeAudio bool
	var yes bool

	cmd := &cobra.Command{
		Use:   "share <id>",
		Short: "生成公开分享链接 / Create a public share link",
		Long: `Create a publicly accessible share link for a note.
This changes who can view the note and therefore requires confirmation.`,
		Example: `  getnote note share 1896830231705320746
  getnote note share 1896830231705320746 --exclude-audio --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			approved, err := ui.ConfirmDestructive(cmd, yes, fmt.Sprintf("Create a public share link for note %s?", args[0]))
			if err != nil {
				return err
			}
			if !approved {
				fmt.Fprintln(cmd.OutOrStdout(), "Cancelled.")
				return nil
			}
			resp, err := client.New("").NoteShare(args[0], excludeAudio)
			if err != nil {
				return ui.FriendlyError(err)
			}
			if outputFormat(cmd) == "json" {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(resp)
			}
			fmt.Fprintln(cmd.OutOrStdout(), resp.Data.ShareURL)
			return nil
		},
	}
	cmd.Flags().BoolVar(&excludeAudio, "exclude-audio", false, "Exclude audio from the shared note")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Confirm creating a public share link without prompting")
	return cmd
}

func outputFormat(cmd *cobra.Command) string {
	f, _ := cmd.Root().PersistentFlags().GetString("output")
	return f
}
