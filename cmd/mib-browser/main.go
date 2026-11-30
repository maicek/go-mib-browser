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
	for _, arg := range os.Args[1:] {
		if arg == "--mcp" {
			runMCPStdio()
			return
		}
	}

	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-signalChan
		_ = mcp.StopSSEServer()
		smi.Cleanup()
		os.Exit(0)
	}()

	CreateOsWindow()
}

func runMCPStdio() {
	smi.Init()
	defer smi.Cleanup()

	if err := mcp.StartStdioServer(); err != nil {
		fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
		os.Exit(1)
	}
}
