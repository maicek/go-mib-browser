package main

import (
	"os"

	"github.com/AllenDang/cimgui-go/backend"
	"github.com/AllenDang/cimgui-go/backend/glfwbackend"
	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/adrg/xdg"
	"github.com/maicek/go-mib-browser/gui"
	"github.com/maicek/go-mib-browser/mcp"
	"github.com/maicek/go-mib-browser/smi"
)

var (
	showMetricsWindow bool = false
	showDemoWindow    bool = false
)

// CreateOsWindow initializes and runs the main desktop GUI window.
func CreateOsWindow() {
	bnd, err := backend.CreateBackend(glfwbackend.NewGLFWBackend())
	if err != nil {
		panic(err)
	}

	bnd.SetBgColor(imgui.NewVec4(0.09, 0.10, 0.13, 1.0))
	bnd.CreateWindow("MIB Browser", 1280, 720)
	bnd.SetTargetFPS(120)

	io := imgui.CurrentIO()

	flags := io.ConfigFlags() | imgui.ConfigFlagsDockingEnable
	flags = flags &^ imgui.ConfigFlagsViewportsEnable
	io.SetConfigFlags(flags)

	xdgDir, _ := xdg.DataFile("maicek_mib_browser/imgui.ini")
	io.SetIniFilename(xdgDir)

	bnd.SetCloseCallback(func() {
		_ = mcp.StopSSEServer()
		smi.Cleanup()
		os.Exit(0)
	})

	smi.Init()
	gui.Init()

	gui.InitFont()
	gui.ApplyTheme()

	first := true
	bnd.Run(func() {
		if first {
			bnd.SetSwapInterval(glfwbackend.GLFWSwapIntervalVsync)
			first = false
		}
		gui.RenderStandaloneLayout()

		if showMetricsWindow {
			imgui.ShowMetricsWindowV(&showMetricsWindow)
		}

		if showDemoWindow {
			imgui.ShowDemoWindowV(&showDemoWindow)
		}

		if imgui.BeginMainMenuBar() {
			if imgui.BeginMenu("View") {
				if imgui.MenuItemBoolV("ImGui Metrics (DevTools)", "", showMetricsWindow, true) {
					showMetricsWindow = !showMetricsWindow
				}
				if imgui.MenuItemBoolV("ImGui Demo Window", "", showDemoWindow, true) {
					showDemoWindow = !showDemoWindow
				}
				imgui.EndMenu()
			}
			if imgui.BeginMenu("AI") {
				running := mcp.IsServerRunning()
				if imgui.MenuItemBoolV("Enable MCP Server (127.0.0.1:8080)", "", running, true) {
					if running {
						if err := mcp.StopSSEServer(); err != nil {
							gui.SetStatus("Failed to stop MCP server: "+err.Error(), true)
						} else {
							gui.SetStatus("MCP HTTP server stopped", false)
						}
					} else {
						if err := mcp.StartSSEServer(8080); err != nil {
							gui.SetStatus("Failed to start MCP server: "+err.Error(), true)
						} else {
							gui.SetStatus("MCP HTTP server listening on 127.0.0.1:8080", false)
						}
					}
				}
				imgui.EndMenu()
			}
			imgui.EndMainMenuBar()
		}
	})
}
