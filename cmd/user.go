package cmd

import (
	"encoding/json"
	"errors"

	"github.com/iswalle/getnote-cli/internal/client"
	"github.com/spf13/cobra"
)

func newUserCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "user", Short: "读取或生成自己的画像，或查询记忆统计"}
	cmd.AddCommand(&cobra.Command{Use: "profile", Example: `  getnote user profile -o json`, Short: "读取已有的「小步眼中的你」画像；不限会员，不生成", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		r, e := client.New("").UserProfile()
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
	}})
	cmd.AddCommand(&cobra.Command{Use: "memory-assets", Example: `  getnote user memory-assets -o json`, Short: "查询笔记、知识库内容等数量；不读取具体记忆或时间线", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		r, e := client.New("").MemoryAssets()
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
	}})
	var confirmed bool
	generate := &cobra.Command{
		Use:     "generate-profile",
		Example: "  getnote user generate-profile --yes -o json",
		Short:   "确认后申请首次生成个人画像",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !confirmed {
				return errors.New("请先确认要生成个人画像，再使用 --yes")
			}
			result, err := client.New("").GenerateUserProfile()
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		},
	}
	generate.Flags().BoolVar(&confirmed, "yes", false, "确认申请首次生成画像")
	cmd.AddCommand(generate)
	return cmd
}
