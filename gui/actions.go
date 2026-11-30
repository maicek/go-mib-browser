package gui

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maicek/go-mib-browser/devices"
	"github.com/maicek/go-mib-browser/smi"
	"github.com/maicek/go-mib-browser/snmp"
)

var (
	statusMu      sync.RWMutex
	statusMessage = "Ready"
	statusIsError = false

	walkMu     sync.Mutex
	walkCancel context.CancelFunc
	isWalking  atomic.Bool
)

func SetStatus(msg string, isError bool) {
	statusMu.Lock()
	statusMessage = msg
	statusIsError = isError
	statusMu.Unlock()
}

func GetStatus() (string, bool) {
	statusMu.RLock()
	defer statusMu.RUnlock()
	return statusMessage, statusIsError
}

func IsWalking() bool {
	return isWalking.Load()
}

func StopWalk() {
	walkMu.Lock()
	cancel := walkCancel
	walkMu.Unlock()
	if cancel != nil {
		cancel()
		SetStatus("Walk cancelled", false)
	}
}

func (m *MainResultTable) Get(identifier string) {
	dev := devices.GetSelected()
	if dev == nil {
		SetStatus("No device selected. Add or select a device first.", true)
		return
	}

	oid, err := smi.ResolveToOID(identifier)
	if err != nil {
		SetStatus(fmt.Sprintf("Invalid OID/symbol %q: %v", identifier, err), true)
		return
	}

	SetStatus("GET "+oid+"...", false)

	client, err := snmp.SetupSnmp(dev)
	if err != nil {
		SetStatus("SNMP connect error: "+err.Error(), true)
		return
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := client.Get(ctx, oid)
	if err != nil {
		SetStatus("SNMP GET error: "+err.Error(), true)
		return
	}

	m.AddResult(result)
	SetStatus(fmt.Sprintf("GET %s completed", oid), false)
}

func (m *MainResultTable) Walk(identifier string) {
	dev := devices.GetSelected()
	if dev == nil {
		SetStatus("No device selected. Add or select a device first.", true)
		return
	}

	oid, err := smi.ResolveToOID(identifier)
	if err != nil {
		SetStatus(fmt.Sprintf("Invalid OID/symbol %q: %v", identifier, err), true)
		return
	}

	StopWalk()

	client, err := snmp.SetupSnmp(dev)
	if err != nil {
		SetStatus("SNMP connect error: "+err.Error(), true)
		return
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	walkMu.Lock()
	walkCancel = cancel
	walkMu.Unlock()
	isWalking.Store(true)
	defer func() {
		cancel()
		walkMu.Lock()
		walkCancel = nil
		walkMu.Unlock()
		isWalking.Store(false)
	}()

	SetStatus(fmt.Sprintf("Walking %s...", oid), false)

	results, errChan, innerCancel := client.Walk(ctx, oid)
	defer innerCancel()

	count := 0
	var walkErr error

	for results != nil || errChan != nil {
		select {
		case result, ok := <-results:
			if !ok {
				results = nil
				continue
			}
			m.AddResult(result)
			count++
			if count%10 == 0 {
				SetStatus(fmt.Sprintf("Walking %s... (%d items)", oid, count), false)
			}
		case err, ok := <-errChan:
			if !ok {
				errChan = nil
				continue
			}
			if err != nil {
				walkErr = err
			}
		}
	}

	if ctx.Err() != nil {
		SetStatus(fmt.Sprintf("Walk stopped (%d items collected)", count), false)
		return
	}
	if walkErr != nil {
		SetStatus(fmt.Sprintf("Walk error after %d items: %v", count, walkErr), true)
		return
	}
	SetStatus(fmt.Sprintf("Walk %s finished (%d items)", oid, count), false)
}
