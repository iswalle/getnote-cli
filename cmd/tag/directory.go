package tag

import (
	"encoding/json"
	"github.com/iswalle/getnote-cli/internal/client"
	"github.com/spf13/cobra"
)

func newDirectoryCmd() *cobra.Command {
	var query string
	var page, size int
	cmd := &cobra.Command{Use: "directory", Example: `  getnote tag directory --query 工作 --page-size 20 -o json`, Short: "分页查询当前账号标签和真实 ID；旧 tag list <note_id> 不变", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		r, e := client.New("").ListNoteTags(query, page, size)
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
	}}
	cmd.Flags().StringVar(&query, "query", "", "标签名前缀")
	cmd.Flags().IntVar(&page, "page", 1, "页码；has_more 时加1，保留筛选")
	cmd.Flags().IntVar(&size, "page-size", 50, "每页1..100")
	return cmd
}
