package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sleepinggenius2/gosmi"

	"github.com/maicek/go-mib-browser/devices"
	"github.com/maicek/go-mib-browser/gui"
	"github.com/maicek/go-mib-browser/smi"
	"github.com/maicek/go-mib-browser/snmp"
)

func getVersion(ver string) gosnmp.SnmpVersion {
	if ver == "1" || ver == "v1" {
		return gosnmp.Version1
	}
	if ver == "3" || ver == "v3" {
		return gosnmp.Version3
	}
	return gosnmp.Version2c
}

func getSnmpClient(ip, community, version string) (*snmp.SnmpClient, error) {
	device := &devices.Device{
		IpAddr:      ip,
		Community:   community,
		SnmpVersion: getVersion(version),
		SnmpPort:    161, // default
	}
	return snmp.SetupSnmp(device)
}

func handleSnmpGet(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	ip, _ := args["ip"].(string)
	community, _ := args["community"].(string)
	version, _ := args["version"].(string)
	oid, _ := args["oid"].(string)

	client, err := getSnmpClient(ip, community, version)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to connect: %v", err)), nil
	}
	defer client.Snmp.Conn.Close()

	pdu, err := client.Get(oid)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed GET: %v", err)), nil
	}

	valStr := fmt.Sprintf("%v", pdu.Value)
	return mcp.NewToolResultText(fmt.Sprintf("OID: %s\nType: %v\nValue: %s", pdu.Name, pdu.Type, valStr)), nil
}

func handleSnmpWalk(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	ip, _ := args["ip"].(string)
	community, _ := args["community"].(string)
	version, _ := args["version"].(string)
	oid, _ := args["oid"].(string)

	client, err := getSnmpClient(ip, community, version)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to connect: %v", err)), nil
	}
	defer client.Snmp.Conn.Close()

	resultsChan, errChan, cancel := client.Walk(oid)
	defer cancel()

	var lines []string
	var walkErr error

	for {
		select {
		case <-ctx.Done():
			return mcp.NewToolResultError("Context cancelled during walk"), nil
		case pdu, ok := <-resultsChan:
			if !ok {
				resultsChan = nil
			} else {
				if len(lines) < 200 { // limit output to avoid huge results
					lines = append(lines, fmt.Sprintf("%s = %v", pdu.Name, pdu.Value))
				} else if len(lines) == 200 {
					lines = append(lines, "... (truncated, too many results)")
				}
			}
		case err, ok := <-errChan:
			if !ok {
				errChan = nil
			} else {
				walkErr = err
			}
		}

		if resultsChan == nil && errChan == nil {
			break
		}
	}

	if walkErr != nil {
		lines = append(lines, fmt.Sprintf("Walk finished with error: %v", walkErr))
	}

	return mcp.NewToolResultText(strings.Join(lines, "\n")), nil
}

func handleMibSearch(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	query, _ := args["query"].(string)
	query = strings.ToLower(query)

	smi.TreeMutex.RLock()
	root := smi.RootNode
	smi.TreeMutex.RUnlock()

	var matches []string
	var searchFunc func(node *smi.MibNode)

	searchFunc = func(node *smi.MibNode) {
		if node == nil {
			return
		}

		if strings.Contains(strings.ToLower(node.Name), query) || strings.Contains(strings.ToLower(node.Description), query) {
			if len(matches) < 50 {
				matches = append(matches, fmt.Sprintf("Name: %s\nOID: %s\nModule: %s\n", node.Name, node.OID, node.SourceMib))
			}
		}

		for _, child := range node.Children {
			searchFunc(child)
		}
	}

	searchFunc(root)

	if len(matches) == 0 {
		return mcp.NewToolResultText("No MIB nodes found matching the query."), nil
	}

	return mcp.NewToolResultText(strings.Join(matches, "\n---\n")), nil
}

func handleMibResolve(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	identifier, _ := args["identifier"].(string)

	node, err := smi.GetOidInfo(identifier)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to resolve %s: %v", identifier, err)), nil
	}

	result := fmt.Sprintf("Name: %s\nOID: %s\nType: %s\nDescription: %s\n", node.Name, node.Oid.String(), node.Kind.String(), node.Description)
	return mcp.NewToolResultText(result), nil
}

func handleMibCodegen(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	nodeName, _ := args["node_name"].(string)

	node, err := smi.GetOidInfo(nodeName)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to resolve node %s: %v", nodeName, err)), nil
	}

	code := gui.GenerateGoCodeForNode(node.Oid.String())
	if code == "" {
		return mcp.NewToolResultError(fmt.Sprintf("Could not generate code for node %s", nodeName)), nil
	}

	return mcp.NewToolResultText(code), nil
}

// handleMibListModules returns a list of all loaded MIB modules.
func handleMibListModules(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	mods := gosmi.GetLoadedModules()
	if len(mods) == 0 {
		return mcp.NewToolResultText("No MIB modules loaded."), nil
	}

	var lines []string
	for _, mod := range mods {
		lines = append(lines, fmt.Sprintf("- %s", mod.Name))
	}

	return mcp.NewToolResultText(fmt.Sprintf("Loaded MIB modules (%d):\n%s", len(mods), strings.Join(lines, "\n"))), nil
}

// handleMibLoadFile loads a MIB file from disk into the MIB tree.
func handleMibLoadFile(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	filePath, _ := args["file_path"].(string)
	if filePath == "" {
		return mcp.NewToolResultError("file_path is required"), nil
	}

	err := smi.LoadFromFile(filePath, false)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to load MIB file %s: %v", filePath, err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Successfully loaded MIB file: %s", filePath)), nil
}

// handleDeviceList returns the list of configured SNMP devices.
func handleDeviceList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	devs := devices.Devices
	if len(devs) == 0 {
		return mcp.NewToolResultText("No devices configured."), nil
	}

	type deviceInfo struct {
		Name        string `json:"name"`
		IP          string `json:"ip"`
		Port        int32  `json:"port"`
		SNMPVersion string `json:"snmp_version"`
		Community   string `json:"community,omitempty"`
		UserName    string `json:"user_name,omitempty"`
	}

	var result []deviceInfo
	for _, d := range devs {
		ver := "v2c"
		switch d.SnmpVersion {
		case gosnmp.Version1:
			ver = "v1"
		case gosnmp.Version3:
			ver = "v3"
		}
		info := deviceInfo{
			Name:        d.Name,
			IP:          d.IpAddr,
			Port:        d.SnmpPort,
			SNMPVersion: ver,
		}
		if d.SnmpVersion != gosnmp.Version3 {
			info.Community = d.Community
		} else {
			info.UserName = d.UserName
		}
		result = append(result, info)
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(data)), nil
}

// handleMibTree returns a subtree of the loaded MIB tree starting from a given OID or root.
func handleMibTree(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}

	oid, _ := args["oid"].(string)
	maxDepthF, _ := args["max_depth"].(float64) // JSON numbers are float64
	maxDepth := int(maxDepthF)
	if maxDepth <= 0 {
		maxDepth = 3
	}
	if maxDepth > 10 {
		maxDepth = 10
	}

	smi.TreeMutex.RLock()
	root := smi.RootNode
	smi.TreeMutex.RUnlock()

	if root == nil {
		return mcp.NewToolResultText("MIB tree is not loaded."), nil
	}

	// Find starting node
	startNode := root
	if oid != "" {
		startNode = findNodeByOID(root, oid)
		if startNode == nil {
			return mcp.NewToolResultError(fmt.Sprintf("Node with OID %s not found in tree", oid)), nil
		}
	}

	var sb strings.Builder
	renderTreeText(&sb, startNode, 0, maxDepth)
	return mcp.NewToolResultText(sb.String()), nil
}

// findNodeByOID recursively searches the MIB tree for a node matching the given OID.
func findNodeByOID(node *smi.MibNode, oid string) *smi.MibNode {
	if node == nil {
		return nil
	}
	normalizedOID := strings.TrimPrefix(oid, ".")
	nodeOID := strings.TrimPrefix(node.OID, ".")

	if nodeOID == normalizedOID {
		return node
	}
	for _, child := range node.Children {
		if found := findNodeByOID(child, oid); found != nil {
			return found
		}
	}
	return nil
}

// renderTreeText renders a textual tree representation of a MIB node and its children.
func renderTreeText(sb *strings.Builder, node *smi.MibNode, depth, maxDepth int) {
	if node == nil || depth > maxDepth {
		return
	}

	indent := strings.Repeat("  ", depth)
	if node.OID != "" {
		sb.WriteString(fmt.Sprintf("%s%s (%s)", indent, node.Name, node.OID))
	} else {
		sb.WriteString(fmt.Sprintf("%s%s", indent, node.Name))
	}

	if node.Type != "" {
		sb.WriteString(fmt.Sprintf(" [%s]", node.Type))
	}
	sb.WriteString("\n")

	if depth < maxDepth {
		for _, child := range node.Children {
			renderTreeText(sb, child, depth+1, maxDepth)
		}
	} else if len(node.Children) > 0 {
		sb.WriteString(fmt.Sprintf("%s  ... (%d children)\n", indent, len(node.Children)))
	}
}
