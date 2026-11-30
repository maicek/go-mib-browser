package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sleepinggenius2/gosmi"
	"github.com/sleepinggenius2/gosmi/types"

	"github.com/maicek/go-mib-browser/codegen"
	"github.com/maicek/go-mib-browser/devices"
	"github.com/maicek/go-mib-browser/smi"
	"github.com/maicek/go-mib-browser/snmp"
)

func getVersion(ver string) gosnmp.SnmpVersion {
	switch strings.ToLower(strings.TrimSpace(ver)) {
	case "1", "v1":
		return gosnmp.Version1
	case "3", "v3":
		return gosnmp.Version3
	default:
		return gosnmp.Version2c
	}
}

func resolveSnmpClientFromArgs(args map[string]interface{}) (*snmp.SnmpClient, error) {
	deviceName, _ := args["device"].(string)
	if strings.TrimSpace(deviceName) != "" {
		dev := devices.FindByName(deviceName)
		if dev == nil {
			return nil, fmt.Errorf("saved device %q not found", deviceName)
		}
		return snmp.SetupSnmp(dev)
	}

	ip, _ := args["ip"].(string)
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return nil, fmt.Errorf("either 'device' or 'ip' is required")
	}

	community, _ := args["community"].(string)
	version, _ := args["version"].(string)
	if community == "" && getVersion(version) != gosnmp.Version3 {
		community = "public"
	}

	port := int32(161)
	if portF, ok := args["port"].(float64); ok && portF > 0 && portF <= 65535 {
		port = int32(portF)
	}

	dev := &devices.Device{
		IpAddr:      ip,
		Community:   community,
		SnmpVersion: getVersion(version),
		SnmpPort:    port,
	}
	return snmp.SetupSnmp(dev)
}

func resolveTargetOID(raw string) (string, error) {
	resolved, err := smi.ResolveToOID(raw)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func formatPDULabel(pdu *gosnmp.SnmpPDU) (label string, formattedVal string) {
	if pdu == nil {
		return "", ""
	}
	node, err := smi.GetOidInfo(pdu.Name)
	formattedVal = smi.FormatPDUValue(pdu, node)
	if err == nil && node != nil && node.Name != "" {
		nodeOID := "." + strings.TrimPrefix(node.Oid.String(), ".")
		pduOID := "." + strings.TrimPrefix(pdu.Name, ".")
		suffix := strings.TrimPrefix(pduOID, nodeOID)
		return node.Name + suffix, formattedVal
	}
	return pdu.Name, formattedVal
}

func handleSnmpGet(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}

	oidInput, _ := args["oid"].(string)
	oid, err := resolveTargetOID(oidInput)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Invalid OID or MIB symbol %q: %v", oidInput, err)), nil
	}

	client, err := resolveSnmpClientFromArgs(args)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to connect: %v", err)), nil
	}
	defer client.Close()

	pdu, err := client.Get(ctx, oid)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed GET: %v", err)), nil
	}

	label, valStr := formatPDULabel(pdu)
	return mcp.NewToolResultText(fmt.Sprintf("Name: %s\nOID: %s\nType: %v\nValue: %s", label, pdu.Name, pdu.Type, valStr)), nil
}

func handleSnmpWalk(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}

	oidInput, _ := args["oid"].(string)
	oid, err := resolveTargetOID(oidInput)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Invalid OID or MIB symbol %q: %v", oidInput, err)), nil
	}

	maxResults := 200
	if mrF, ok := args["max_results"].(float64); ok && mrF > 0 {
		maxResults = int(mrF)
	}
	if maxResults > 2000 {
		maxResults = 2000
	}

	client, err := resolveSnmpClientFromArgs(args)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to connect: %v", err)), nil
	}
	defer client.Close()

	resultsChan, errChan, cancel := client.Walk(ctx, oid)
	defer cancel()

	var lines []string
	var walkErr error
	truncated := false

	for resultsChan != nil || errChan != nil {
		select {
		case <-ctx.Done():
			return mcp.NewToolResultError("Context cancelled during walk"), nil
		case pdu, ok := <-resultsChan:
			if !ok {
				resultsChan = nil
				continue
			}
			if len(lines) < maxResults {
				label, valStr := formatPDULabel(pdu)
				lines = append(lines, fmt.Sprintf("%s (%s) = %s", label, pdu.Name, valStr))
			} else {
				truncated = true
				cancel()
				resultsChan = nil
			}
		case err, ok := <-errChan:
			if !ok {
				errChan = nil
				continue
			}
			if err != nil && !truncated {
				walkErr = err
			}
		}
	}

	if truncated {
		lines = append(lines, fmt.Sprintf("... (truncated at %d results)", maxResults))
	}
	if walkErr != nil {
		lines = append(lines, fmt.Sprintf("Walk finished with error: %v", walkErr))
	}
	if len(lines) == 0 {
		return mcp.NewToolResultText("Walk returned no results."), nil
	}

	return mcp.NewToolResultText(strings.Join(lines, "\n")), nil
}

func handleSnmpTable(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}

	tableInput, _ := args["table"].(string)
	if strings.TrimSpace(tableInput) == "" {
		return mcp.NewToolResultError("table is required"), nil
	}

	node, err := smi.GetOidInfo(tableInput)
	if err != nil || node == nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to resolve table %q: %v", tableInput, err)), nil
	}

	rowNode := *node
	if node.Kind == types.NodeTable {
		rowNode = node.GetRow()
	}

	walkOID := "." + strings.TrimPrefix(rowNode.Oid.String(), ".")
	rowOIDPrefix := walkOID + "."

	maxRows := 100
	if mrF, ok := args["max_rows"].(float64); ok && mrF > 0 {
		maxRows = int(mrF)
	}
	if maxRows > 1000 {
		maxRows = 1000
	}

	client, err := resolveSnmpClientFromArgs(args)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to connect: %v", err)), nil
	}
	defer client.Close()

	// Map column OID suffixes to column metadata
	colBySubID := make(map[string]gosmi.SmiNode)
	var columnNames []string
	_, colOrder := rowNode.GetColumns()
	for _, colName := range colOrder {
		if col, cErr := gosmi.GetNode(colName); cErr == nil {
			colOID := "." + strings.TrimPrefix(col.Oid.String(), ".")
			sub := strings.TrimPrefix(colOID, rowOIDPrefix)
			colBySubID[sub] = col
			columnNames = append(columnNames, col.Name)
		}
	}

	resultsChan, errChan, cancel := client.Walk(ctx, walkOID)
	defer cancel()

	rowsMap := make(map[string]map[string]string)
	var rowOrder []string
	var walkErr error
	truncated := false

	for resultsChan != nil || errChan != nil {
		select {
		case <-ctx.Done():
			return mcp.NewToolResultError("Context cancelled during table walk"), nil
		case pdu, ok := <-resultsChan:
			if !ok {
				resultsChan = nil
				continue
			}
			pduOID := "." + strings.TrimPrefix(pdu.Name, ".")
			if !strings.HasPrefix(pduOID, rowOIDPrefix) {
				continue
			}
			rel := strings.TrimPrefix(pduOID, rowOIDPrefix)
			colSub, idxKey, hasSep := strings.Cut(rel, ".")
			if !hasSep || idxKey == "" {
				continue
			}

			row, exists := rowsMap[idxKey]
			if !exists {
				if len(rowOrder) >= maxRows {
					truncated = true
					cancel()
					resultsChan = nil
					continue
				}
				row = map[string]string{"_index": idxKey}
				rowsMap[idxKey] = row
				rowOrder = append(rowOrder, idxKey)
			}

			if colNode, found := colBySubID[colSub]; found {
				row[colNode.Name] = smi.FormatPDUValue(pdu, &colNode)
			} else {
				row["col_"+colSub] = smi.FormatPDUValue(pdu, nil)
			}
		case err, ok := <-errChan:
			if !ok {
				errChan = nil
				continue
			}
			if err != nil && !truncated {
				walkErr = err
			}
		}
	}

	rows := make([]map[string]string, 0, len(rowOrder))
	for _, idxKey := range rowOrder {
		rows = append(rows, rowsMap[idxKey])
	}

	payload := struct {
		Table     string              `json:"table"`
		OID       string              `json:"oid"`
		Columns   []string            `json:"columns,omitempty"`
		RowCount  int                 `json:"row_count"`
		Truncated bool                `json:"truncated"`
		Error     string              `json:"error,omitempty"`
		Rows      []map[string]string `json:"rows"`
	}{
		Table:     node.Name,
		OID:       strings.TrimPrefix(walkOID, "."),
		Columns:   columnNames,
		RowCount:  len(rows),
		Truncated: truncated,
		Rows:      rows,
	}
	if walkErr != nil {
		payload.Error = walkErr.Error()
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to encode table JSON: %v", err)), nil
	}
	return mcp.NewToolResultText(string(encoded)), nil
}

func handleMibSearch(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	query, _ := args["query"].(string)
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return mcp.NewToolResultError("query is required"), nil
	}

	moduleFilter, _ := args["module"].(string)
	moduleFilter = strings.ToLower(strings.TrimSpace(moduleFilter))

	limit := 50
	if limF, ok := args["limit"].(float64); ok && limF > 0 {
		limit = int(limF)
	}
	if limit > 200 {
		limit = 200
	}

	smi.TreeMutex.RLock()
	root := smi.RootNode
	smi.TreeMutex.RUnlock()

	var matches []string
	var searchFunc func(node *smi.MibNode)

	searchFunc = func(node *smi.MibNode) {
		if node == nil || len(matches) >= limit {
			return
		}

		moduleMatches := moduleFilter == "" || strings.EqualFold(node.SourceMib, moduleFilter)
		if moduleMatches && (strings.Contains(strings.ToLower(node.Name), query) ||
			strings.Contains(strings.ToLower(node.OID), query) ||
			strings.Contains(strings.ToLower(node.Description), query)) {
			entry := fmt.Sprintf("Name: %s\nOID: %s\nModule: %s", node.Name, node.OID, node.SourceMib)
			if node.Type != "" {
				entry += fmt.Sprintf("\nType: %s", node.Type)
			}
			if node.Access != "" {
				entry += fmt.Sprintf("\nAccess: %s", node.Access)
			}
			matches = append(matches, entry+"\n")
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
	if strings.TrimSpace(identifier) == "" {
		return mcp.NewToolResultError("identifier is required"), nil
	}

	node, err := smi.GetOidInfo(identifier)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to resolve %s: %v", identifier, err)), nil
	}

	details := smi.ExtractNodeDetails(*node)
	modName := ""
	if mod := node.GetModule(); mod.Name != "" {
		modName = mod.Name
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Name: %s\n", node.Name))
	sb.WriteString(fmt.Sprintf("OID: %s\n", node.Oid.String()))
	if modName != "" {
		sb.WriteString(fmt.Sprintf("Module: %s\n", modName))
	}
	sb.WriteString(fmt.Sprintf("Kind: %s\n", node.Kind.String()))
	if node.Access.String() != "" {
		sb.WriteString(fmt.Sprintf("Access: %s\n", node.Access.String()))
	}
	if details.Syntax != "" {
		sb.WriteString(fmt.Sprintf("Syntax: %s\n", details.Syntax))
	}
	if details.Indexes != "" {
		sb.WriteString(fmt.Sprintf("Indexes: %s\n", details.Indexes))
	}
	if details.DefVal != "" {
		sb.WriteString(fmt.Sprintf("DefVal: %s\n", details.DefVal))
	}
	if node.Description != "" {
		sb.WriteString(fmt.Sprintf("Description: %s\n", node.Description))
	}

	return mcp.NewToolResultText(sb.String()), nil
}

func handleMibCodegen(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	nodeName, _ := args["node_name"].(string)
	importPath, _ := args["import_path"].(string)

	node, err := smi.GetOidInfo(nodeName)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to resolve node %s: %v", nodeName, err)), nil
	}

	code := codegen.GenerateGoCodeForNode(node.Oid.String(), codegen.Options{
		SnmpImportPath: importPath,
	})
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

	var names []string
	for _, mod := range mods {
		names = append(names, mod.Name)
	}
	sort.Strings(names)

	var lines []string
	for _, name := range names {
		lines = append(lines, "- "+name)
	}

	return mcp.NewToolResultText(fmt.Sprintf("Loaded MIB modules (%d):\n%s", len(lines), strings.Join(lines, "\n"))), nil
}

// handleMibLoadFile loads a MIB file from disk into the MIB tree.
func handleMibLoadFile(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments"), nil
	}
	filePath, _ := args["file_path"].(string)
	if strings.TrimSpace(filePath) == "" {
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
	devs := devices.ListSnapshot()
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
		if d == nil {
			continue
		}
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
	maxDepthF, _ := args["max_depth"].(float64)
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

	startNode := root
	if strings.TrimSpace(oid) != "" {
		resolvedOID, err := smi.ResolveToOID(oid)
		if err == nil {
			oid = resolvedOID
		}
		startNode = findNodeByOID(root, oid)
		if startNode == nil {
			return mcp.NewToolResultError(fmt.Sprintf("Node with OID %s not found in tree", oid)), nil
		}
	}

	var sb strings.Builder
	renderTreeText(&sb, startNode, 0, maxDepth)
	return mcp.NewToolResultText(sb.String()), nil
}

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
