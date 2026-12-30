package passwordmanager

import (
	"embed"
	"html/template"
	"log"
	"net/http"
	"os"

	"password-manager/api"
	"password-manager/database"
	"password-manager/service"

	"github.com/gin-gonic/gin"
)

//go:embed web/index.html
var webFS embed.FS

type Options struct{ AllowCustomPassword bool }

func Start(addr string) error { return StartWithOptions(addr, Options{}) }

func StartWithOptions(addr string, options Options) error {
	if err := os.MkdirAll("./data", 0755); err != nil {
		return err
	}
	if err := database.Init(); err != nil {
		return err
	}
	if err := service.NewDeviceService().EnsureEncryptedStorage(); err != nil {
		return err
	}

	closeLog, err := service.InitOperationLog()
	if err != nil {
		return err
	}
	defer closeLog()
	if err := service.RecoverInterruptedOperations(); err != nil {
		return err
	}
	r := gin.Default()
	r.Use(api.PasswordOptions(options.AllowCustomPassword))
	r.SetHTMLTemplate(template.Must(template.ParseFS(webFS, "web/index.html")))

	api.RegisterDeviceRouter(r)
	api.RegisterWebRouter(r)
	api.RegisterMockTelnetRouter(r)
	api.RegisterPasswordRouter(r)
	startDeviceOnlineMonitor()

	listener, err := listenWeb(addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	url := browserURL(listener.Addr())
	log.Printf("KC521B WEB 已启动：%s（监听 %s）", url, listener.Addr())
	if err := openBrowser(url); err != nil {
		log.Printf("自动打开浏览器失败，请手动访问 %s：%v", url, err)
	}
	return http.Serve(listener, r)
}
