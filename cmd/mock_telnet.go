package cmd

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"anytime/utils/ftp"
	"github.com/spf13/cobra"
)

var mockTelnetCmd = &cobra.Command{
	Use:   "mock-telnet",
	Short: "启动一个模拟 Telnet 服务端",
	Long:  "启动一个模拟 Telnet 服务端，用于 password-manager 和改密命令的联调测试。",
	RunE: func(cmd *cobra.Command, args []string) error {
		addr, err := cmd.Flags().GetString("addr")
		if err != nil {
			return err
		}

		srv, err := ftp.StartMockTelnetServer(addr)
		if err != nil {
			return err
		}
		defer srv.Close()

		log.Printf("mock telnet server listening on %s", srv.Addr())

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		defer signal.Stop(sigCh)

		<-sigCh
		fmt.Println("mock telnet server stopped")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(mockTelnetCmd)
	mockTelnetCmd.Flags().String("addr", "127.0.0.1:2323", "监听地址")
}
