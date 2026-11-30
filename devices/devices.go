package devices

import (
	"fmt"
	"strings"
	"sync"

	"github.com/gosnmp/gosnmp"
)

type Device struct {
	Name        string             `json:"name"`
	IpAddr      string             `json:"ip_addr"`
	SnmpVersion gosnmp.SnmpVersion `json:"snmp_version"`
	SnmpPort    int32              `json:"snmp_port"`

	// SNMP v1, v2c
	Community      string `json:"community"`
	WriteCommunity string `json:"write_community"`

	// SNMP v3
	UserName     string                    `json:"user_name"`
	AuthPassword string                    `json:"auth_password"`
	PrivPassword string                    `json:"priv_password"`
	AuthProtocol gosnmp.SnmpV3AuthProtocol `json:"auth_protocol"`
	PrivProtocol gosnmp.SnmpV3PrivProtocol `json:"priv_protocol"`
}

var (
	Mu             sync.RWMutex
	Devices        []*Device = make([]*Device, 0)
	SelectedDevice int
)

func init() {
	loaded, _ := LoadDevices()
	Mu.Lock()
	Devices = loaded
	Mu.Unlock()
}

func AddNewDevice() {
	Mu.Lock()
	defer Mu.Unlock()
	Devices = append(Devices, &Device{
		Name:           "",
		IpAddr:         "",
		SnmpVersion:    gosnmp.Version2c,
		SnmpPort:       161,
		Community:      "public",
		WriteCommunity: "private",
	})
	SelectedDevice = len(Devices) - 1
}

// Remove deletes this device instance from the global slice safely.
func (d *Device) Remove() error {
	return RemoveByPtr(d)
}

func RemoveByPtr(target *Device) error {
	if target == nil {
		return fmt.Errorf("device is nil")
	}
	Mu.Lock()
	defer Mu.Unlock()
	for i, dev := range Devices {
		if dev == target {
			return removeAtLocked(i)
		}
	}
	return fmt.Errorf("device not found")
}

func RemoveAt(idx int) error {
	Mu.Lock()
	defer Mu.Unlock()
	return removeAtLocked(idx)
}

func removeAtLocked(idx int) error {
	if idx < 0 || idx >= len(Devices) {
		return fmt.Errorf("invalid device index: %d", idx)
	}
	Devices = append(Devices[:idx], Devices[idx+1:]...)
	if len(Devices) == 0 {
		SelectedDevice = 0
	} else if SelectedDevice >= len(Devices) {
		SelectedDevice = len(Devices) - 1
	} else if SelectedDevice > idx {
		SelectedDevice--
	}
	return nil
}

func SelectDevice(id int) error {
	Mu.Lock()
	defer Mu.Unlock()
	if id < 0 || id >= len(Devices) {
		return fmt.Errorf("invalid device index")
	}
	SelectedDevice = id
	return nil
}

func GetSelected() *Device {
	Mu.RLock()
	defer Mu.RUnlock()
	if SelectedDevice < 0 || SelectedDevice >= len(Devices) {
		return nil
	}
	return Devices[SelectedDevice]
}

// ListSnapshot returns a shallow copy of configured devices safe for concurrent iteration.
func ListSnapshot() []*Device {
	Mu.RLock()
	defer Mu.RUnlock()
	out := make([]*Device, len(Devices))
	copy(out, Devices)
	return out
}

// FindByName returns a copy of the configured device matching the given name (case-insensitive).
func FindByName(name string) *Device {
	target := strings.TrimSpace(name)
	if target == "" {
		return nil
	}
	Mu.RLock()
	defer Mu.RUnlock()
	for _, dev := range Devices {
		if dev != nil && strings.EqualFold(strings.TrimSpace(dev.Name), target) {
			copyDev := *dev
			return &copyDev
		}
	}
	return nil
}
