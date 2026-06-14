/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"anytime/utils/ftp"
	"log"

	"github.com/spf13/cobra"
)

// iec104TransCmd represents the iec104Trans command
var changepasswordCmd = &cobra.Command{
	Use:   "password",
	Short: "为kc521b永久修改密码",
	Long:  `为kc521b永久修改密码`,
	Run: func(cmd *cobra.Command, args []string) {
		t, err := cmd.Flags().GetString("ip")
		if err != nil {
			log.Fatalf("未指定目标KC521B的IP:%v\n", err)
		}
		password, err := cmd.Flags().GetString("password")
		if err != nil {
			log.Fatalf("未指定目标KC521B的密码:%v\n", err)
		}
		reboot, err := cmd.Flags().GetBool("reboot")
		if err != nil {
			log.Fatalf("未指定目标KC521B的重启选项：%v\n", err)
		}
		log.Printf("指定KC521B的IP：【%s】  密码：【%s】 是否重启:%v  \n", t, password, reboot)
		log.Printf("开始修改密码>>>>>>\n")
		telnetClient, err := ftp.NewTelnetClient(t, ftp.DefaultTelnetPort())
		if err != nil {
			log.Fatalf("new telnet client err:%v\n", err)
		}
		if err = telnetClient.Login("root", "root"); err != nil {
			log.Fatalf("执行telnet 登录失败:%v\n", err)
		}
		hash, err := telnetClient.ChangePasswd(password)
		if err != nil {
			log.Fatalf("获取当前密码hash错误:%v", err)
		}
		log.Printf("开始将hash文本【%s】写入文件rc.kbd8000>>>>>>\n", hash)
		err = telnetClient.PersistRootShadow(hash)
		if err != nil {
			log.Fatalf("hash写入文件错误:%v", err)
		}
		if reboot {
			log.Printf("指定重启命令，开始登录并重启>>>>>>\n")
			telnetClient, err := ftp.NewTelnetClient(t, ftp.DefaultTelnetPort())
			if err != nil {
				log.Fatalf("new telnet client err:%v\n", err)
			}
			if err = telnetClient.Login("root", password); err != nil {
				log.Fatalf("执行telnet 登录失败:%v\n", err)
			}
			if err = telnetClient.Reboot(); err != nil {
				log.Fatalf("重启设备失败:%v\n", err)
			}

		}
	},
}

func init() {
	kc521bCmd.AddCommand(changepasswordCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	changepasswordCmd.PersistentFlags().StringP("ip", "i", "", "指定kc521b的IP")
	changepasswordCmd.PersistentFlags().BoolP("reboot", "r", false, "是否对服务器进行重启")
	changepasswordCmd.PersistentFlags().StringP("password", "p", "Sbbdlyx123", "指定kc521b的密码")
	changepasswordCmd.MarkPersistentFlagRequired("ip")
	changepasswordCmd.MarkPersistentFlagRequired("password")
}
