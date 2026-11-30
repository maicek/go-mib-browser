package smi

import (
	"net"
	"testing"

	"github.com/gosnmp/gosnmp"
)

func TestResolveToOIDAndFormatPDUValue(t *testing.T) {
	Init()
	t.Cleanup(Cleanup)

	tests := []struct {
		in   string
		want string
	}{
		{"1.3.6.1.2.1.1.1.0", ".1.3.6.1.2.1.1.1.0"},
		{"sysDescr", ".1.3.6.1.2.1.1.1"},
		{"sysDescr.0", ".1.3.6.1.2.1.1.1.0"},
		{"ifDescr.5", ".1.3.6.1.2.1.2.2.1.2.5"},
	}

	for _, tc := range tests {
		got, err := ResolveToOID(tc.in)
		if err != nil {
			t.Fatalf("ResolveToOID(%q) failed: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ResolveToOID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if _, err := ResolveToOID("nonExistentSymbol123"); err == nil {
		t.Fatal("expected error for unknown MIB symbol")
	}

	// OctetString ASCII
	asciiPDU := &gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.1.1.0", Type: gosnmp.OctetString, Value: []byte("Linux airOS")}
	if got := FormatPDUValue(asciiPDU, nil); got != "Linux airOS" {
		t.Errorf("expected ASCII string, got %q", got)
	}

	// OctetString MAC (6 binary bytes)
	macPDU := &gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.2.2.1.6.1", Type: gosnmp.OctetString, Value: []byte{0x24, 0x5a, 0x4c, 0x11, 0x22, 0x33}}
	if got := FormatPDUValue(macPDU, nil); got != "24:5A:4C:11:22:33" {
		t.Errorf("expected formatted MAC, got %q", got)
	}

	// TimeTicks
	ticksPDU := &gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.1.3.0", Type: gosnmp.TimeTicks, Value: uint32(366100)}
	if got := FormatPDUValue(ticksPDU, nil); got != "01:01:01 (366100)" {
		t.Errorf("expected formatted TimeTicks, got %q", got)
	}

	// IPAddress
	ipPDU := &gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.4.20.1.1", Type: gosnmp.IPAddress, Value: net.ParseIP("192.168.1.1")}
	if got := FormatPDUValue(ipPDU, nil); got != "192.168.1.1" {
		t.Errorf("expected IP string, got %q", got)
	}
}
