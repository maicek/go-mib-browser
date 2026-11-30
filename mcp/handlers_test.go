package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/maicek/go-mib-browser/devices"
	"github.com/maicek/go-mib-browser/smi"
)

func makeReq(args map[string]interface{}) mcp.CallToolRequest {
	return mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: args,
		},
	}
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil || len(res.Content) == 0 {
		t.Fatal("empty tool result")
	}
	tc, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", res.Content[0])
	}
	return tc.Text
}

func TestMCPMibTools(t *testing.T) {
	smi.Init()
	t.Cleanup(smi.Cleanup)

	res, err := handleMibResolve(context.Background(), makeReq(map[string]interface{}{
		"identifier": "ifAdminStatus",
	}))
	if err != nil {
		t.Fatalf("handleMibResolve error: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", resultText(t, res))
	}
	txt := resultText(t, res)
	for _, want := range []string{"Name: ifAdminStatus", "Module: IF-MIB", "Access:", "Syntax:"} {
		if !strings.Contains(txt, want) {
			t.Errorf("expected mib_resolve output to contain %q, got:\n%s", want, txt)
		}
	}

	searchRes, err := handleMibSearch(context.Background(), makeReq(map[string]interface{}{
		"query":  "ifOperStatus",
		"module": "IF-MIB",
		"limit":  float64(5),
	}))
	if err != nil || searchRes.IsError {
		t.Fatalf("handleMibSearch failed: %v", err)
	}
	if !strings.Contains(resultText(t, searchRes), "ifOperStatus") {
		t.Fatalf("expected ifOperStatus in search output")
	}

	codegenRes, err := handleMibCodegen(context.Background(), makeReq(map[string]interface{}{
		"node_name":   "ifEntry",
		"import_path": "example.com/test/snmp",
	}))
	if err != nil || codegenRes.IsError {
		t.Fatalf("handleMibCodegen failed: %v", err)
	}
	cgTxt := resultText(t, codegenRes)
	if !strings.Contains(cgTxt, `device_snmp "example.com/test/snmp"`) || !strings.Contains(cgTxt, "type ifEntry struct") {
		t.Fatalf("unexpected codegen result:\n%s", cgTxt)
	}

	treeRes, err := handleMibTree(context.Background(), makeReq(map[string]interface{}{
		"oid":       "ifTable",
		"max_depth": float64(2),
	}))
	if err != nil || treeRes.IsError {
		t.Fatalf("handleMibTree failed: %v", err)
	}
	if !strings.Contains(resultText(t, treeRes), "ifEntry") {
		t.Fatalf("expected ifEntry in mib_tree output, got:\n%s", resultText(t, treeRes))
	}
}

func TestMCPDeviceListAndClientResolution(t *testing.T) {
	devices.Mu.Lock()
	orig := devices.Devices
	devices.Devices = []*devices.Device{
		{
			Name:      "TestRouter",
			IpAddr:    "192.0.2.10",
			Community: "ro_comm",
			SnmpPort:  1161,
		},
	}
	devices.Mu.Unlock()
	t.Cleanup(func() {
		devices.Mu.Lock()
		devices.Devices = orig
		devices.Mu.Unlock()
	})

	res, err := handleDeviceList(context.Background(), makeReq(map[string]interface{}{}))
	if err != nil || res.IsError {
		t.Fatalf("handleDeviceList failed: %v", err)
	}
	txt := resultText(t, res)
	if !strings.Contains(txt, `"TestRouter"`) || !strings.Contains(txt, `"ro_comm"`) {
		t.Fatalf("unexpected device_list output:\n%s", txt)
	}

	if _, err := resolveSnmpClientFromArgs(map[string]interface{}{"device": "MissingDevice"}); err == nil {
		t.Fatal("expected error for unknown device name")
	}
	if _, err := resolveSnmpClientFromArgs(map[string]interface{}{}); err == nil {
		t.Fatal("expected error when neither device nor ip is provided")
	}
}
