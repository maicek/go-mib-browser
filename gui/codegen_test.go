package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/maicek/go-mib-browser/smi"
)

func TestCodegen(t *testing.T) {
	// Initialize gosmi
	smi.Init()

	// OID of ifEntry is 1.3.6.1.2.1.2.2.1
	code := generateGoCodeForNode("1.3.6.1.2.1.2.2.1")
	if code == "" {
		t.Fatal("Failed to generate code for ifEntry OID")
	}

	fmt.Println("=== Generated Code for ifEntry ===")
	fmt.Println(code)
	fmt.Println("=================================")

	// Verify typical parts of the generated code
	if !strings.Contains(code, "package if_mib") {
		t.Errorf("Expected package if_mib, got other")
	}
	if !strings.Contains(code, "type ifEntry struct") {
		t.Errorf("Expected type ifEntry struct definition")
	}
	if !strings.Contains(code, "Descr string `snmp:\"2\"`") {
		t.Errorf("Expected field Descr with column tag 2")
	}
	if !strings.Contains(code, "Index int32 `snmp:\"index\"`") {
		t.Errorf("Expected field Index with tag index and type int32")
	}
	if !strings.Contains(code, "AdminStatus IfAdminStatus `snmp:\"7\"`") {
		t.Errorf("Expected field AdminStatus with custom type IfAdminStatus")
	}
	if !strings.Contains(code, "OperStatus IfOperStatus `snmp:\"8\"`") {
		t.Errorf("Expected field OperStatus with custom type IfOperStatus")
	}
	if !strings.Contains(code, "type IfAdminStatus int") {
		t.Errorf("Expected enum type IfAdminStatus definition")
	}
	if !strings.Contains(code, "IfAdminStatusUp IfAdminStatus = 1") {
		t.Errorf("Expected enum constant IfAdminStatusUp")
	}
	if !strings.Contains(code, "type IfOperStatus int") {
		t.Errorf("Expected enum type IfOperStatus definition")
	}
	if !strings.Contains(code, "IfOperStatusLowerLayerDown IfOperStatus = 7") {
		t.Errorf("Expected enum constant IfOperStatusLowerLayerDown")
	}
	if !strings.Contains(code, "func (e IfAdminStatus) String() string") {
		t.Errorf("Expected String() method for IfAdminStatus")
	}
	if !strings.Contains(code, "func (e IfAdminStatus) ToString() string") {
		t.Errorf("Expected ToString() method for IfAdminStatus")
	}
	if !strings.Contains(code, "return \"lowerLayerDown\"") {
		t.Errorf("Expected string representation of lowerLayerDown")
	}
	if !strings.Contains(code, "func GetIfEntryTable") {
		t.Errorf("Expected helper function GetIfEntryTable")
	}
	if !strings.Contains(code, "func GetIfEntry") {
		t.Errorf("Expected helper function GetIfEntry")
	}
}
