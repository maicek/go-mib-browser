package snmp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/maicek/go-mib-browser/devices"
)

type SnmpClient struct {
	Device *devices.Device
	Snmp   *gosnmp.GoSNMP
}

func SetupSnmp(device *devices.Device) (*SnmpClient, error) {
	if device == nil {
		return nil, fmt.Errorf("no device selected")
	}
	ip := strings.TrimSpace(device.IpAddr)
	if ip == "" {
		return nil, fmt.Errorf("device IP address is empty")
	}

	port := uint16(161)
	if device.SnmpPort > 0 && device.SnmpPort <= 65535 {
		port = uint16(device.SnmpPort)
	}

	snmp := &gosnmp.GoSNMP{
		Target:                  ip,
		Port:                    port,
		Transport:               "udp",
		UseUnconnectedUDPSocket: true,
		Retries:                 1,
		Version:                 device.SnmpVersion,
		Timeout:                 10 * time.Second,
		MaxOids:                 10,
		MaxRepetitions:          25,
	}

	switch device.SnmpVersion {
	case gosnmp.Version2c, gosnmp.Version1:
		snmp.Community = device.Community
	case gosnmp.Version3:
		snmp.SecurityModel = gosnmp.UserSecurityModel
		hasAuth := device.AuthProtocol != gosnmp.NoAuth && device.AuthPassword != ""
		hasPriv := device.PrivProtocol != gosnmp.NoPriv && device.PrivPassword != ""

		switch {
		case hasAuth && hasPriv:
			snmp.MsgFlags = gosnmp.AuthPriv
		case hasAuth:
			snmp.MsgFlags = gosnmp.AuthNoPriv
		default:
			snmp.MsgFlags = gosnmp.NoAuthNoPriv
		}

		snmp.SecurityParameters = &gosnmp.UsmSecurityParameters{
			UserName:                 device.UserName,
			AuthenticationProtocol:   device.AuthProtocol,
			PrivacyProtocol:          device.PrivProtocol,
			AuthenticationPassphrase: device.AuthPassword,
			PrivacyPassphrase:        device.PrivPassword,
		}
	}

	client := &SnmpClient{
		Device: device,
		Snmp:   snmp,
	}

	if err := client.Snmp.Connect(); err != nil {
		return nil, err
	}

	return client, nil
}

func (s *SnmpClient) Close() error {
	if s != nil && s.Snmp != nil && s.Snmp.Conn != nil {
		return s.Snmp.Conn.Close()
	}
	return nil
}

func (s *SnmpClient) Get(ctx context.Context, oid string) (*gosnmp.SnmpPDU, error) {
	if s == nil || s.Snmp == nil {
		return nil, fmt.Errorf("SNMP client is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.Snmp.Context = ctx

	result, err := s.Snmp.Get([]string{oid})
	if err != nil {
		return nil, err
	}

	if len(result.Variables) > 0 {
		return &result.Variables[0], nil
	}

	return nil, fmt.Errorf("OID %s not found", oid)
}

func (s *SnmpClient) Walk(parentCtx context.Context, oid string) (<-chan *gosnmp.SnmpPDU, <-chan error, context.CancelFunc) {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	results := make(chan *gosnmp.SnmpPDU, 100)
	errorChan := make(chan error, 1)

	go func() {
		defer close(results)
		defer close(errorChan)
		defer cancel()

		s.Snmp.Context = ctx

		walkFn := func(pdu gosnmp.SnmpPDU) error {
			pduCopy := pdu
			select {
			case results <- &pduCopy:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		var err error
		if s.Snmp.Version == gosnmp.Version1 {
			err = s.Snmp.Walk(oid, walkFn)
		} else {
			err = s.Snmp.BulkWalk(oid, walkFn)
		}

		if err != nil && ctx.Err() == nil {
			errorChan <- err
		}
	}()

	return results, errorChan, cancel
}
