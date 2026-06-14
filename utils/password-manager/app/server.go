package passwordmanager

import (
	"embed"
	"html/template"
	"log"
	"os"

	"password-manager/api"
	"password-manager/database"
	"password-manager/service"

	"github.com/gin-gonic/gin"
)

//go:embed web/index.html
var webFS embed.FS

func Start(addr string) error {
	if err := os.MkdirAll("./data", 0755); err != nil {
		return err
	}
	if err := database.Init(); err != nil {
		return err
	}
	if err := service.NewDeviceService().EnsureEncryptedStorage(); err != nil {
		return err
	}

	r := gin.Default()
	r.SetHTMLTemplate(template.Must(template.ParseFS(webFS, "web/index.html")))

	api.RegisterDeviceRouter(r)
	api.RegisterWebRouter(r)
	api.RegisterMockTelnetRouter(r)
	api.RegisterPasswordRouter(r)
	startDeviceOnlineMonitor()

	log.Println("server start " + addr)

	return r.Run(addr)
}
