package cmd

import (
	"log"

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
		log.Printf("kc521b web listening on %s\n", addr)
		return passwordmanager.Start(addr)
	},
}

func init() {
	kc521bCmd.AddCommand(kc521bWebCmd)
	kc521bWebCmd.Flags().String("addr", ":8080", "Web 服务监听地址")
}
