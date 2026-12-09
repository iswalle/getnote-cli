package note

import (
	"encoding/json"
	"fmt"
	"github.com/iswalle/getnote-cli/internal/client"
	"github.com/iswalle/getnote-cli/internal/ui"
	"github.com/spf13/cobra"
)

func newAppendCmd() *cobra.Command {
	var req client.NoteAppendRequest
	var yes bool
	cmd := &cobra.Command{Use: "append <id>", Example: `  getnote note append 1922071641760757698 --content "补充项目进展" --expected-version 3 --request-id progress-20261209 --yes`, Short: "向笔记末尾追加文字，保留原文", Long: "先读 note <id> 的 version 并确认目标与新增内容。重试必须保留内容、版本及请求编号；冲突或结果不确定时先核对笔记，禁止换版本盲写。", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		req.NoteID = args[0]
		if !cmd.Flags().Changed("expected-version") {
			return fmt.Errorf("--expected-version is required")
		}
		ok, e := ui.ConfirmDestructive(cmd, yes, "Append the supplied text to note "+args[0]+"? Existing content will be preserved.")
		if e != nil {
			return e
		}
		if !ok {
			return fmt.Errorf("append cancelled")
		}
		r, e := client.New("").NoteAppend(req)
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
	}}
	cmd.Flags().StringVar(&req.Content, "content", "", "仅本次新增正文")
	cmd.Flags().Int64Var(&req.ExpectedVersion, "expected-version", 0, "详情返回的数字 version")
	cmd.Flags().StringVar(&req.ClientRequestID, "request-id", "", "操作唯一编号，原样重试时保持不变")
	cmd.Flags().BoolVar(&yes, "yes", false, "已确认目标笔记与新增内容")
	_ = cmd.MarkFlagRequired("content")
	_ = cmd.MarkFlagRequired("request-id")
	return cmd
}
