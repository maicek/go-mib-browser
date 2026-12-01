package mcp

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var (
	serverMu   sync.Mutex
	httpServer *http.Server
	isRunning  atomic.Bool
)

const serverInstructions = `MIB Browser MCP Server — an SNMP MIB management and network query tool.

Available capabilities:
- Query SNMP devices using GET, WALK, and structured TABLE operations
- Supports both ad-hoc parameters (ip, community, version, port) and saved devices by name (including SNMPv3)
- Search loaded MIB definitions by name, OID, module, or description
- Resolve OIDs or MIB names with full syntax, access, enum, index, and default value metadata
- Generate Go struct and helper code from MIB table/group definitions (including composite/string keys)
- List and load MIB modules from disk
- List configured SNMP target devices
- Browse the MIB object tree with configurable depth

MIB modules are pre-loaded at startup (SNMPv2-SMI, SNMPv2-TC, SNMPv2-MIB, IF-MIB). Additional MIBs can be loaded from files.`

func IsServerRunning() bool {
	return isRunning.Load()
}

func newMCPServer() *server.MCPServer {
	s := server.NewMCPServer(
		"mib-browser-mcp",
		"1.1.0",
		server.WithToolCapabilities(true),
		server.WithInstructions(serverInstructions),
	)

	RegisterTools(s)
	return s
}

// StartStdioServer starts the MCP server using stdio transport (stdin/stdout JSON-RPC).
func StartStdioServer() error {
	s := newMCPServer()
	return server.ServeStdio(s)
}

// StartSSEServer starts the MCP server over localhost HTTP on the specified port.
func StartSSEServer(port int) error {
	serverMu.Lock()
	defer serverMu.Unlock()

	if isRunning.Load() {
		return fmt.Errorf("MCP server is already running")
	}

	s := newMCPServer()

	streamableHandler := server.NewStreamableHTTPServer(s,
		server.WithEndpointPath("/message"),
		server.WithStreamableHTTPCORS(
			server.WithCORSAllowedOrigins("http://127.0.0.1:*", "http://localhost:*"),
			server.WithCORSAllowedMethods("GET", "POST", "OPTIONS"),
			server.WithCORSAllowedHeaders("Content-Type", "Authorization", "Last-Event-ID", "Mcp-Session-Id"),
		),
	)

	sseHandler := server.NewSSEServer(s,
		server.WithSSEEndpoint("/sse"),
		server.WithMessageEndpoint("/message"),
		server.WithSSECORS(
			server.WithCORSAllowedOrigins("http://127.0.0.1:*", "http://localhost:*"),
			server.WithCORSAllowedMethods("GET", "POST", "OPTIONS"),
			server.WithCORSAllowedHeaders("Content-Type", "Authorization", "Last-Event-ID", "Mcp-Session-Id"),
		),
	)

	// Support both legacy SSE clients (GET without Mcp-Session-Id + POST ?sessionId=...)
	// and Streamable HTTP clients (POST initialize / GET with Mcp-Session-Id).
	combinedHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.Path == "/sse" || r.Header.Get("Mcp-Session-Id") == "" {
				sseHandler.SSEHandler().ServeHTTP(w, r)
				return
			}
		}
		if r.Method == http.MethodPost && r.URL.Query().Get("sessionId") != "" {
			sseHandler.MessageHandler().ServeHTTP(w, r)
			return
		}
		streamableHandler.ServeHTTP(w, r)
	})

	mux := http.NewServeMux()
	mux.Handle("/sse", sseHandler.SSEHandler())
	mux.Handle("/message", combinedHandler)
	mux.Handle("/", combinedHandler)

	srv := &http.Server{
		Addr:              fmt.Sprintf("127.0.0.1:%d", port),
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Printf("MCP HTTP %s %s", r.Method, r.URL.String())
			mux.ServeHTTP(w, r)
		}),
	}

	httpServer = srv
	isRunning.Store(true)

	go func() {
		log.Printf("Starting MCP HTTP server on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("MCP HTTP server error: %v", err)
		}
		serverMu.Lock()
		if httpServer == srv {
			httpServer = nil
			isRunning.Store(false)
		}
		serverMu.Unlock()
	}()

	return nil
}

// StopSSEServer stops the running MCP HTTP server with a bounded shutdown timeout.
func StopSSEServer() error {
	serverMu.Lock()
	srv := httpServer
	if !isRunning.Load() || srv == nil {
		serverMu.Unlock()
		return nil
	}
	serverMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := srv.Shutdown(ctx)

	serverMu.Lock()
	if httpServer == srv {
		httpServer = nil
		isRunning.Store(false)
	}
	serverMu.Unlock()

	return err
}

func RegisterTools(s *server.MCPServer) {
	// snmp_get
	snmpGetTool := mcp.NewTool("snmp_get",
		mcp.WithDescription("Perform an SNMP GET operation for a specific OID or MIB symbol (e.g. sysDescr.0) on a target device or saved device name"),
		mcp.WithString("device", mcp.Description("Saved device name from device_list (optional; supports SNMPv1/v2c/v3)")),
		mcp.WithString("ip", mcp.Description("Target device IP address (required if 'device' is not provided)")),
		mcp.WithString("community", mcp.Description("SNMP Community string (defaults to 'public' for v1/v2c)")),
		mcp.WithString("version", mcp.Description("SNMP Version ('1', '2c', or '3'; defaults to '2c')")),
		mcp.WithNumber("port", mcp.Description("SNMP UDP port (defaults to 161)")),
		mcp.WithString("oid", mcp.Required(), mcp.Description("OID or MIB symbol with optional instance suffix (e.g. .1.3.6.1.2.1.1.1.0 or sysDescr.0)")),
	)
	s.AddTool(snmpGetTool, handleSnmpGet)

	// snmp_walk
	snmpWalkTool := mcp.NewTool("snmp_walk",
		mcp.WithDescription("Perform an SNMP WALK (or BulkWalk for v2c/v3) on an OID subtree or MIB symbol"),
		mcp.WithString("device", mcp.Description("Saved device name from device_list (optional; supports SNMPv1/v2c/v3)")),
		mcp.WithString("ip", mcp.Description("Target device IP address (required if 'device' is not provided)")),
		mcp.WithString("community", mcp.Description("SNMP Community string (defaults to 'public' for v1/v2c)")),
		mcp.WithString("version", mcp.Description("SNMP Version ('1', '2c', or '3'; defaults to '2c')")),
		mcp.WithNumber("port", mcp.Description("SNMP UDP port (defaults to 161)")),
		mcp.WithString("oid", mcp.Required(), mcp.Description("Starting OID or MIB symbol (e.g. .1.3.6.1.2.1.2.2 or ifTable)")),
		mcp.WithNumber("max_results", mcp.Description("Maximum number of PDUs to return before stopping walk (default 200, max 2000)")),
	)
	s.AddTool(snmpWalkTool, handleSnmpWalk)

	// snmp_table
	snmpTableTool := mcp.NewTool("snmp_table",
		mcp.WithDescription("Walk an SNMP MIB table and return structured JSON rows mapped to MIB column names and formatted values"),
		mcp.WithString("device", mcp.Description("Saved device name from device_list (optional; supports SNMPv1/v2c/v3)")),
		mcp.WithString("ip", mcp.Description("Target device IP address (required if 'device' is not provided)")),
		mcp.WithString("community", mcp.Description("SNMP Community string (defaults to 'public' for v1/v2c)")),
		mcp.WithString("version", mcp.Description("SNMP Version ('1', '2c', or '3'; defaults to '2c')")),
		mcp.WithNumber("port", mcp.Description("SNMP UDP port (defaults to 161)")),
		mcp.WithString("table", mcp.Required(), mcp.Description("MIB table/row name or OID (e.g. ifTable, ifEntry, or 1.3.6.1.2.1.2.2)")),
		mcp.WithNumber("max_rows", mcp.Description("Maximum number of table rows to collect (default 100, max 1000)")),
	)
	s.AddTool(snmpTableTool, handleSnmpTable)

	// mib_search
	mibSearchTool := mcp.NewTool("mib_search",
		mcp.WithDescription("Search loaded MIBs for nodes matching a query string (name, OID, or description)"),
		mcp.WithString("query", mcp.Required(), mcp.Description("Keyword or OID fragment to search for")),
		mcp.WithString("module", mcp.Description("Optional MIB module name filter (e.g. IF-MIB)")),
		mcp.WithNumber("limit", mcp.Description("Maximum number of matches to return (default 50, max 200)")),
	)
	s.AddTool(mibSearchTool, handleMibSearch)

	// mib_resolve
	mibResolveTool := mcp.NewTool("mib_resolve",
		mcp.WithDescription("Resolve an OID to a MIB node or a MIB name to an OID, returning syntax, access, enums, indexes, and description"),
		mcp.WithString("identifier", mcp.Required(), mcp.Description("OID (e.g. .1.3.6.1.2.1.1.1) or Name (e.g. sysDescr)")),
	)
	s.AddTool(mibResolveTool, handleMibResolve)

	// mib_codegen
	mibCodegenTool := mcp.NewTool("mib_codegen",
		mcp.WithDescription("Generate Golang struct and SNMP helper code for a given MIB node, group, or table"),
		mcp.WithString("node_name", mcp.Required(), mcp.Description("The name or OID of the MIB node (e.g. ifTable, ifEntry)")),
		mcp.WithString("import_path", mcp.Description("Optional Go import path for DeviceSnmp package (default: pl.globit/nms/snmp)")),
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
