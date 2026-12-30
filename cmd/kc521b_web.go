package cmd

import (
	passwordmanager "password-manager/app"

	"github.com/spf13/cobra"
)

var kc521bWebCmd = &cobra.Command{
	Use:   "web",
	Short: "启动 kc521b Web 管理后台",
	Long:  "启动 kc521b Web 管理后台，用于设备管理、批量改密和历史回退。",
	RunE: func(cmd *cobra.Command, args []string) error {
		addr, err := cmd.Flags().GetString("addr")
		if err != nil {
			return err
		}
		enabled, err := cmd.Flags().GetBool("password")
		if err != nil {
			return err
		}
		return passwordmanager.StartWithOptions(addr, passwordmanager.Options{AllowCustomPassword: enabled})
	},
}

func init() {
	kc521bCmd.AddCommand(kc521bWebCmd)
	kc521bWebCmd.Flags().Bool("password", false, "允许在页面指定自定义改密密码")
	kc521bWebCmd.Flags().String("addr", ":8080", "Web 服务监听地址")
}

func startKC521BWeb(addr string) error {
	return passwordmanager.Start(addr)
}
