package main

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/maicek/go-mib-browser/mcp"
	"github.com/maicek/go-mib-browser/smi"
)

func init() {
	// Only lock OS thread when running GUI mode.
	// In MCP stdio mode we don't need OpenGL thread affinity.
	for _, arg := range os.Args[1:] {
		if arg == "--mcp" {
			return
		}
	}
	runtime.LockOSThread()
}

func main() {
	// Check for --mcp flag: run headless stdio MCP server
	for _, arg := range os.Args[1:] {
		if arg == "--mcp" {
			runMCPStdio()
			return
		}
	}

	// Default: run GUI
	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-signalChan
		fmt.Printf("close")
		os.Exit(0)
	}()

	CreateOsWindow()
}

// runMCPStdio starts the MCP server in headless stdio mode.
// SMI/MIB modules are initialized without the GUI, then the
// stdio JSON-RPC transport takes over stdin/stdout.
func runMCPStdio() {
	// Initialize MIB modules headlessly (no GUI, no clipboard, no ImGui)
	smi.Init()

	if err := mcp.StartStdioServer(); err != nil {
		fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
		os.Exit(1)
	}
}
