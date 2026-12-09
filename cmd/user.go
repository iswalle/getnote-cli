package cmd

import (
	"encoding/json"
	"github.com/iswalle/getnote-cli/internal/client"
	"github.com/spf13/cobra"
)

func newUserCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "user", Short: "读取当前授权用户的画像或记忆统计"}
	cmd.AddCommand(&cobra.Command{Use: "profile", Example: `  getnote user profile -o json`, Short: "读取已有的「小步眼中的你」画像；不生成，不读取统计", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		r, e := client.New("").UserProfile()
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
	}})
	cmd.AddCommand(&cobra.Command{Use: "memory-assets", Example: `  getnote user memory-assets -o json`, Short: "读取各来源记忆数量；total 不是笔记数，不自行加总", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		r, e := client.New("").MemoryAssets()
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
	}})
	return cmd
}
