package mcp

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var (
	httpServer *http.Server
	IsRunning  bool
)

const serverInstructions = `MIB Browser MCP Server — an SNMP MIB management and network query tool.

Available capabilities:
- Query SNMP devices using GET and WALK operations
- Search loaded MIB definitions by name or description
- Resolve OIDs to human-readable MIB names and vice-versa
- Generate Go struct code from MIB table/group definitions
- List and load MIB modules from disk
- List configured SNMP target devices
- Browse the MIB object tree with configurable depth

When querying SNMP devices, you need: IP address, community string (e.g. "public"), SNMP version (e.g. "2c"), and an OID.
MIB modules are pre-loaded at startup (SNMPv2-SMI, SNMPv2-TC, SNMPv2-MIB, IF-MIB). Additional MIBs can be loaded from files.`

func newMCPServer() *server.MCPServer {
	s := server.NewMCPServer(
		"mib-browser-mcp",
		"1.0.0",
		server.WithToolCapabilities(true),
		server.WithInstructions(serverInstructions),
	)

	RegisterTools(s)
	return s
}

// StartStdioServer starts the MCP server using stdio transport (stdin/stdout JSON-RPC).
// This is the primary mode for Antigravity IDE integration.
func StartStdioServer() error {
	s := newMCPServer()
	return server.ServeStdio(s)
}

// StartSSEServer starts the MCP server over HTTP SSE on the specified port.
func StartSSEServer(port int) error {
	if IsRunning {
		return fmt.Errorf("MCP server is already running")
	}

	s := newMCPServer()

	// Create Streamable HTTP server from mcp-go (handles standard POST requests without SSE)
	httpHandler := server.NewStreamableHTTPServer(s,
		server.WithEndpointPath("/message"),
		server.WithStreamableHTTPCORS(
			server.WithCORSAllowedOrigins("*"),
			server.WithCORSAllowedMethods("GET", "POST", "OPTIONS"),
			server.WithCORSAllowedHeaders("Content-Type", "Authorization", "Last-Event-ID", "Mcp-Session-Id"),
		),
	)

	mux := http.NewServeMux()
	mux.Handle("/message", httpHandler)
	// We map the root as well in case they use just the port
	mux.Handle("/", httpHandler)

	httpServer = &http.Server{
		Addr: fmt.Sprintf(":%d", port),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Printf("MCP HTTP %s %s", r.Method, r.URL.String())
			mux.ServeHTTP(w, r)
		}),
	}

	IsRunning = true

	go func() {
		log.Printf("Starting MCP SSE server on %s", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("MCP SSE server error: %v", err)
		}
		IsRunning = false
	}()

	return nil
}

// StopSSEServer stops the running MCP server.
func StopSSEServer() error {
	if !IsRunning || httpServer == nil {
		return nil
	}
	err := httpServer.Shutdown(context.Background())
	if err == nil {
		IsRunning = false
	}
	return err
}

func RegisterTools(s *server.MCPServer) {
	// snmp_get
	snmpGetTool := mcp.NewTool("snmp_get",
		mcp.WithDescription("Perform an SNMP GET operation for a specific OID on a target device"),
		mcp.WithString("ip", mcp.Required(), mcp.Description("Target device IP address")),
		mcp.WithString("community", mcp.Required(), mcp.Description("SNMP Community string")),
		mcp.WithString("version", mcp.Required(), mcp.Description("SNMP Version (e.g., '2c' or '3')")),
		mcp.WithString("oid", mcp.Required(), mcp.Description("The OID to GET")),
	)
	s.AddTool(snmpGetTool, handleSnmpGet)

	// snmp_walk
	snmpWalkTool := mcp.NewTool("snmp_walk",
		mcp.WithDescription("Perform an SNMP WALK operation for a specific OID tree on a target device"),
		mcp.WithString("ip", mcp.Required(), mcp.Description("Target device IP address")),
		mcp.WithString("community", mcp.Required(), mcp.Description("SNMP Community string")),
		mcp.WithString("version", mcp.Required(), mcp.Description("SNMP Version")),
		mcp.WithString("oid", mcp.Required(), mcp.Description("The starting OID for the WALK")),
	)
	s.AddTool(snmpWalkTool, handleSnmpWalk)

	// mib_search
	mibSearchTool := mcp.NewTool("mib_search",
		mcp.WithDescription("Search loaded MIBs for nodes matching a query string"),
		mcp.WithString("query", mcp.Required(), mcp.Description("Keyword to search for in node names or descriptions")),
	)
	s.AddTool(mibSearchTool, handleMibSearch)

	// mib_resolve
	mibResolveTool := mcp.NewTool("mib_resolve",
		mcp.WithDescription("Resolve an OID to a MIB name, or a MIB name to an OID"),
		mcp.WithString("identifier", mcp.Required(), mcp.Description("OID (e.g. .1.3.6.1.2.1.1.1) or Name (e.g. sysDescr)")),
	)
	s.AddTool(mibResolveTool, handleMibResolve)

	// mib_codegen
	mibCodegenTool := mcp.NewTool("mib_codegen",
		mcp.WithDescription("Generate Golang struct code for a given MIB node or table"),
		mcp.WithString("node_name", mcp.Required(), mcp.Description("The name of the MIB node (e.g., ifTable)")),
	)
	s.AddTool(mibCodegenTool, handleMibCodegen)

	// mib_list_modules
	mibListModulesTool := mcp.NewTool("mib_list_modules",
		mcp.WithDescription("List all currently loaded MIB modules"),
	)
	s.AddTool(mibListModulesTool, handleMibListModules)

	// mib_load_file
	mibLoadFileTool := mcp.NewTool("mib_load_file",
		mcp.WithDescription("Load a MIB definition file from disk into the MIB tree. The file must be in standard ASN.1 MIB format."),
		mcp.WithString("file_path", mcp.Required(), mcp.Description("Absolute path to the MIB file to load")),
	)
	s.AddTool(mibLoadFileTool, handleMibLoadFile)

	// device_list
	deviceListTool := mcp.NewTool("device_list",
		mcp.WithDescription("List all configured SNMP target devices with their connection parameters"),
	)
	s.AddTool(deviceListTool, handleDeviceList)

	// mib_tree
	mibTreeTool := mcp.NewTool("mib_tree",
		mcp.WithDescription("Browse the loaded MIB object tree. Returns a textual tree view starting from root or a specific OID."),
		mcp.WithString("oid", mcp.Description("Starting OID to browse from (optional, defaults to root)")),
		mcp.WithNumber("max_depth", mcp.Description("Maximum depth of tree traversal (1-10, default 3)")),
	)
	s.AddTool(mibTreeTool, handleMibTree)
}
