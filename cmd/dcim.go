/*
Copyright © 2024 chunhui.li
*/
package cmd

import (
	"github.com/spf13/cobra"
)

// dcimCmd represents the dcim command
var dcimCmd = &cobra.Command{
	Use:   "dcim",
	Short: "DCIM 设备管理相关操作",
	Long:  `提供 DCIM 设备的各种操作功能，包括测点添加、设备管理等。`,
}

func init() {
	rootCmd.AddCommand(dcimCmd)
}

const (
	insertURI = "/dcim/common/insertMetric"
	updateURI = "/dcim/dataInitialize/updateMultiple"
)
