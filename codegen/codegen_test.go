package codegen

import (
	"strings"
	"testing"

	"github.com/maicek/go-mib-browser/smi"
)

func TestGenerateGoCodeForTable(t *testing.T) {
	smi.Init()
	t.Cleanup(smi.Cleanup)

	code := GenerateGoCodeForNode("1.3.6.1.2.1.2.2.1")
	if code == "" {
		t.Fatal("failed to generate code for ifEntry OID")
	}

	checks := []string{
		"package if_mib",
		`device_snmp "pl.globit/nms/snmp"`,
		"type ifEntry struct",
		"Descr string `snmp:\"2\"`",
		"Index int32 `snmp:\"index\"`",
		"AdminStatus IfAdminStatus `snmp:\"7\"`",
		"OperStatus IfOperStatus `snmp:\"8\"`",
		"type IfAdminStatus int",
		"IfAdminStatusUp IfAdminStatus = 1",
		"IfOperStatusLowerLayerDown IfOperStatus = 7",
		"func (e IfAdminStatus) String() string",
		"func (e IfAdminStatus) ToString() string",
		`return "lowerLayerDown"`,
		"func GetIfEntry(snmp *device_snmp.DeviceSnmp, idx int)",
		"func GetIfEntryTable(snmp *device_snmp.DeviceSnmp)",
	}
	for _, want := range checks {
		if !strings.Contains(code, want) {
			t.Errorf("expected generated code to contain %q\nGot:\n%s", want, code)
		}
	}
}

func TestGenerateGoCodeCustomImportPathAndCompositeIndex(t *testing.T) {
	smi.Init()
	t.Cleanup(smi.Cleanup)

	custom := GenerateGoCodeForNode("system", Options{
		SnmpImportPath: "example.com/custom/snmp",
	})
	if !strings.Contains(custom, `device_snmp "example.com/custom/snmp"`) {
		t.Fatalf("expected custom snmp import path, got:\n%s", custom)
	}
	if !strings.Contains(custom, "type systemGroup struct") {
		t.Fatalf("expected systemGroup struct, got:\n%s", custom)
	}

	// ifXEntry (1.3.6.1.2.1.31.1.1.1) or ifStackEntry (1.3.6.1.2.1.31.1.2.1) has composite index
	composite := GenerateGoCodeForNode("1.3.6.1.2.1.31.1.2.1")
	if composite == "" {
		t.Fatal("expected code for ifStackEntry")
	}
	if !strings.Contains(composite, "GetSNMPTableEntryWithStringKey") {
		t.Fatalf("expected composite index table to use GetSNMPTableEntryWithStringKey, got:\n%s", composite)
	}
	if !strings.Contains(composite, "DecodeSNMPTableWithStringKey") {
		t.Fatalf("expected composite index table to use DecodeSNMPTableWithStringKey, got:\n%s", composite)
	}
}
