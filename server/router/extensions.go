package router

import (
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/extensions/tailscale"
	"NanoKVM-Server/service/extensions/vnc"
	"NanoKVM-Server/service/extensions/wireguard"

	"github.com/gin-gonic/gin"
)

func extensionsRouter(r *gin.Engine) {
	api := r.Group("/api/extensions").Use(middleware.CheckToken())

	ts := tailscale.NewService()
	vncService := vnc.NewService()
	wg := wireguard.NewService()

	api.POST("/tailscale/install", ts.Install)     // install tailscale
	api.POST("/tailscale/uninstall", ts.Uninstall) // uninstall tailscale
	api.GET("/tailscale/status", ts.GetStatus)     // get tailscale status
	api.POST("/tailscale/up", ts.Up)               // run tailscale up
	api.POST("/tailscale/down", ts.Down)           // run tailscale down
	api.POST("/tailscale/login", ts.Login)         // tailscale login
	api.POST("/tailscale/logout", ts.Logout)       // tailscale logout
	api.POST("/tailscale/start", ts.Start)         // tailscale start
	api.POST("/tailscale/stop", ts.Stop)           // tailscale stop
	api.POST("/tailscale/restart", ts.Restart)     // tailscale restart

	api.GET("/wireguard/status", wg.GetStatus)          // get wireguard status
	api.GET("/wireguard/config", wg.GetConfig)          // get wireguard config
	api.POST("/wireguard/config", wg.SaveConfig)        // save wireguard config
	api.GET("/wireguard/export", wg.ExportConfig)       // export wireguard config
	api.POST("/wireguard/generate-key", wg.GenerateKey) // generate wireguard key pair
	api.POST("/wireguard/start", wg.Start)              // start wireguard
	api.POST("/wireguard/stop", wg.Stop)                // stop wireguard
	api.POST("/wireguard/restart", wg.Restart)          // restart wireguard

	api.GET("/vnc/status", vncService.GetStatus)   // get vnc status
	api.GET("/vnc/config", vncService.GetConfig)   // get vnc config
	api.POST("/vnc/config", vncService.SaveConfig) // save vnc config
	api.POST("/vnc/start", vncService.Start)       // start vnc bridge
	api.POST("/vnc/stop", vncService.Stop)         // stop vnc bridge
	api.POST("/vnc/restart", vncService.Restart)   // restart vnc bridge
}
