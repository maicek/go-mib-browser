package snmp

import (
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/maicek/go-mib-browser/devices"
)

func TestSetupSnmpValidationAndV3Flags(t *testing.T) {
	if _, err := SetupSnmp(nil); err == nil {
		t.Fatal("expected error for nil device")
	}
	if _, err := SetupSnmp(&devices.Device{IpAddr: "   "}); err == nil {
		t.Fatal("expected error for empty IP")
	}

	noAuthClient, err := SetupSnmp(&devices.Device{
		IpAddr:       "127.0.0.1",
		SnmpVersion:  gosnmp.Version3,
		UserName:     "rouser",
		AuthProtocol: gosnmp.NoAuth,
		PrivProtocol: gosnmp.NoPriv,
	})
	if err != nil {
		t.Fatalf("SetupSnmp v3 noAuthNoPriv failed: %v", err)
	}
	defer noAuthClient.Close()
	if noAuthClient.Snmp.MsgFlags&gosnmp.AuthPriv != gosnmp.NoAuthNoPriv {
		t.Fatalf("expected NoAuthNoPriv bits, got %v", noAuthClient.Snmp.MsgFlags)
	}

	authNoPrivClient, err := SetupSnmp(&devices.Device{
		IpAddr:       "127.0.0.1",
		SnmpVersion:  gosnmp.Version3,
		UserName:     "rouser",
		AuthProtocol: gosnmp.SHA,
		AuthPassword: "secret",
		PrivProtocol: gosnmp.NoPriv,
	})
	if err != nil {
		t.Fatalf("SetupSnmp v3 authNoPriv failed: %v", err)
	}
	defer authNoPrivClient.Close()
	if authNoPrivClient.Snmp.MsgFlags&gosnmp.AuthPriv != gosnmp.AuthNoPriv {
		t.Fatalf("expected AuthNoPriv bits, got %v", authNoPrivClient.Snmp.MsgFlags)
	}
}
