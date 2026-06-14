/*
Copyright © 2024 chunhui.li
*/
package cmd

import (
	"github.com/spf13/cobra"
)

// dcimCmd represents the dcim command
var kc521bCmd = &cobra.Command{
	Use:   "kc521b",
	Short: "kc521b 管理相关操作",
	Long:  `提供 kc521b 的各种操作功能，包括测点添加、设备管理等。`,
}

func init() {
	rootCmd.AddCommand(kc521bCmd)
}
