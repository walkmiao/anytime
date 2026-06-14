/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"anytime/utils/ftp"
	"log"
	"strings"

	"github.com/spf13/cobra"
)

// iec104TransCmd represents the iec104Trans command
var iec104TransCmd = &cobra.Command{
	Use:   "add104",
	Short: "为IEC104转发添加转发IP和测点",
	Long:  `1、对文件行包含多个空格的处理，已自动纠正`,
	Run: func(cmd *cobra.Command, args []string) {
		t, err := cmd.Flags().GetString("ip")
		if err != nil {
			log.Fatalf("未指定目标KC521B的IP:%v\n", err)
		}
		name, err := cmd.Flags().GetString("name")
		if err != nil {
			log.Fatalf("未指定目标KC521B的名称:%v\n", err)
		}
		reboot, err := cmd.Flags().GetBool("reboot")
		if err != nil {
			log.Fatalf("未指定目标KC521B的重启选项：%v\n", err)
		}
		upload, err := cmd.Flags().GetBool("upload")
		if err != nil {
			log.Fatalf("未指定目标KC521B的是否上传选项：%v\n", err)
		}
		log.Printf("目前KC521B的IP：%s  名称：%s 是否重启:%v 是否上传编辑文件:%v \n", t, name, reboot, upload)
		ftp.ParseConfig()
		var client = ftp.FTPServer{
			Name:   name,
			Addr:   t,
			Upload: upload,
		}
		if !strings.Contains(client.Addr, ":") {
			client.Addr = client.Addr + ":21"
		}
		if err := client.Work(); err != nil {
			log.Printf("处理文件失败:%v\n", err)
		}
		if reboot {
			log.Printf("指定重启命令，开始登录并重启>>>>>>\n")
			telnetClient, err := ftp.NewTelnetClient(t, ftp.DefaultTelnetPort())
			if err != nil {
				log.Fatalf("new telnet client err:%v\n", err)
			}
			if err = telnetClient.Login("root", "root"); err != nil {
				log.Fatalf("执行telnet 登录失败:%v\n", err)
			}
			if err = telnetClient.Reboot(); err != nil {
				log.Fatalf("重启设备失败:%v\n", err)
			}

		}
	},
}

func init() {
	kc521bCmd.AddCommand(iec104TransCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	iec104TransCmd.PersistentFlags().StringP("ip", "i", "", "指定kc521b的IP")
	iec104TransCmd.PersistentFlags().StringP("name", "n", "", "指定kc521b的名称")
	iec104TransCmd.PersistentFlags().BoolP("reboot", "r", false, "是否对服务器进行重启")
	iec104TransCmd.PersistentFlags().BoolP("upload", "u", false, "是否上传编辑文件到服务器")
	iec104TransCmd.MarkPersistentFlagRequired("ip")

}
