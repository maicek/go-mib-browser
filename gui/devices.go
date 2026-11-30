package gui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/gosnmp/gosnmp"
	"github.com/maicek/go-mib-browser/devices"
	"github.com/maicek/go-mib-browser/smi"
	"github.com/maicek/go-mib-browser/snmp"
)

var (
	managingDevices bool
	testStatusMu    sync.RWMutex
	testStatusMap   = make(map[int]string)
)

func setDeviceTestStatus(idx int, msg string) {
	testStatusMu.Lock()
	testStatusMap[idx] = msg
	testStatusMu.Unlock()
}

func getDeviceTestStatus(idx int) string {
	testStatusMu.RLock()
	defer testStatusMu.RUnlock()
	return testStatusMap[idx]
}

func testDeviceConnection(idx int, devSnapshot devices.Device) {
	setDeviceTestStatus(idx, "Testing...")

	client, err := snmp.SetupSnmp(&devSnapshot)
	if err != nil {
		setDeviceTestStatus(idx, "Error: "+err.Error())
		return
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	pdu, err := client.Get(ctx, ".1.3.6.1.2.1.1.1.0")
	if err != nil {
		setDeviceTestStatus(idx, "Failed: "+err.Error())
		return
	}

	setDeviceTestStatus(idx, "OK: "+smi.FormatPDUValue(pdu, nil))
}

func RenderDeviceToolbox() {
	devs := devices.ListSnapshot()
	if len(devs) != 0 {
		selected := devices.GetSelected()
		selectedName := ""
		if selected != nil {
			selectedName = selected.Name
			if selectedName == "" {
				selectedName = selected.IpAddr
			}
		}

		imgui.SetNextItemWidth(220)
		if imgui.BeginCombo("Selected Device", selectedName) {
			for i, device := range devs {
				isActive := selected == device
				label := device.Name
				if label == "" {
					label = device.IpAddr
				}
				if imgui.SelectableBool(fmt.Sprintf("%s##%d", label, i)) {
					_ = devices.SelectDevice(i)
				}

				if isActive {
					imgui.SetItemDefaultFocus()
				}
			}

			imgui.EndCombo()
		}
	} else {
		imgui.TextDisabled("No devices configured")
	}

	imgui.SameLine()
	if imgui.Button("Manage devices") {
		managingDevices = true
	}

	RenderDevicesConfig()
}

func RenderDevicesConfig() {
	if !managingDevices {
		return
	}

	flag := imgui.WindowFlags(0)
	flag |= imgui.WindowFlagsNoDocking
	flag |= imgui.WindowFlagsNoResize
	flag |= imgui.WindowFlagsNoCollapse

	imgui.SetNextWindowSize(imgui.Vec2{X: 520, Y: 620})

	imgui.BeginV("Devices configuration##devicesconfig", &managingDevices, flag)

	devs := devices.ListSnapshot()
	removeIdx := -1

	for i, device := range devs {
		flags := imgui.TreeNodeFlagsDefaultOpen

		if imgui.TreeNodeExStrV(fmt.Sprintf("Device: %s ####deviceconfig_%d", device.Name, i), flags) {
			imgui.InputTextWithHint("Name", "Provide device name", &device.Name, imgui.InputTextFlagsNone, nil)
			imgui.InputTextWithHint("IP", "Provide IP address", &device.IpAddr, imgui.InputTextFlagsNone, nil)

			portFlags := imgui.InputTextFlagsCharsDecimal
			imgui.InputIntV("Port", &device.SnmpPort, 0, 10, portFlags)

			if imgui.BeginCombo("SNMP Version", getSnmpVersionString(device.SnmpVersion)) {
				if imgui.SelectableBool("SNMP V1") {
					device.SnmpVersion = gosnmp.Version1
				}
				if imgui.SelectableBool("SNMP V2c") {
					device.SnmpVersion = gosnmp.Version2c
				}
				if imgui.SelectableBool("SNMP V3") {
					device.SnmpVersion = gosnmp.Version3
				}
				imgui.EndCombo()
			}

			switch device.SnmpVersion {
			case gosnmp.Version2c, gosnmp.Version1:
				imgui.InputTextWithHint("Community (read)", "Provide community", &device.Community, imgui.InputTextFlagsNone, nil)
				imgui.InputTextWithHint("Community (write)", "Provide community", &device.WriteCommunity, imgui.InputTextFlagsNone, nil)
			case gosnmp.Version3:
				if imgui.BeginCombo("Authentication protocol", getAuthProtocolString(device.AuthProtocol)) {
					if imgui.SelectableBool("No authentication") {
						device.AuthProtocol = gosnmp.NoAuth
					}
					if imgui.SelectableBool("MD5") {
						device.AuthProtocol = gosnmp.MD5
					}
					if imgui.SelectableBool("SHA") {
						device.AuthProtocol = gosnmp.SHA
					}
					imgui.EndCombo()
				}

				if imgui.BeginCombo("Privacy protocol", getPrivProtocolString(device.PrivProtocol)) {
					if imgui.SelectableBool("No privacy") {
						device.PrivProtocol = gosnmp.NoPriv
					}
					if imgui.SelectableBool("DES") {
						device.PrivProtocol = gosnmp.DES
					}
					if imgui.SelectableBool("AES") {
						device.PrivProtocol = gosnmp.AES
					}
					imgui.EndCombo()
				}

				imgui.InputTextWithHint("User name", "Provide user name", &device.UserName, imgui.InputTextFlagsNone, nil)

				if device.AuthProtocol != gosnmp.NoAuth {
					imgui.InputTextWithHint("Authentication password", "Provide authentication password", &device.AuthPassword, imgui.InputTextFlagsPassword, nil)
				}

				if device.PrivProtocol != gosnmp.NoPriv {
					imgui.InputTextWithHint("Privacy password", "Provide privacy password", &device.PrivPassword, imgui.InputTextFlagsPassword, nil)
				}
			}

			if imgui.Button(fmt.Sprintf("Test Connection##test_conn_%d", i)) {
				snap := *device
				go testDeviceConnection(i, snap)
			}
			if status := getDeviceTestStatus(i); status != "" {
				imgui.SameLine()
				imgui.TextWrapped(status)
			}

			btnColor := imgui.Vec4{X: 0.5, Y: 0.1, Z: 0.1, W: 1}
			imgui.PushStyleColorVec4(imgui.ColButton, btnColor)
			if imgui.ButtonV(fmt.Sprintf("Remove device##remove_device_%d", i), imgui.Vec2{X: -1, Y: 0}) {
				removeIdx = i
			}
			imgui.PopStyleColor()

			imgui.TreePop()
		}

		imgui.Separator()
	}

	if removeIdx >= 0 {
		_ = devices.RemoveAt(removeIdx)
	}

	if imgui.ButtonV("Add new device", imgui.Vec2{X: -1, Y: 0}) {
		devices.AddNewDevice()
	}

	availY := imgui.ContentRegionAvail().Y
	itemHeight := imgui.FrameHeightWithSpacing()
	if availY > itemHeight {
		imgui.SetCursorPos(imgui.CursorPos().Add(imgui.Vec2{X: 0, Y: availY}).Add(imgui.Vec2{X: 0, Y: itemHeight}).Add(imgui.Vec2{X: 0, Y: -74.0}))
	}

	imgui.TextDisabled("Settings needs to be saved to keep changes on next startup.")

	btnColor := imgui.Vec4{X: 0.1, Y: 0.4, Z: 0.1, W: 1}
	imgui.PushStyleColorVec4(imgui.ColButton, btnColor)

	if imgui.ButtonV("Save", imgui.Vec2{X: -1, Y: 0}) {
		if err := devices.SaveDevices(); err != nil {
			SetStatus("Failed to save devices: "+err.Error(), true)
		} else {
			SetStatus("Devices configuration saved", false)
		}
		managingDevices = false
	}
	imgui.PopStyleColor()

	if imgui.BeginItemTooltip() {
		imgui.Text("This will save the list of devices in app data file.")
		imgui.EndTooltip()
	}

	imgui.End()
}

func getSnmpVersionString(v gosnmp.SnmpVersion) string {
	switch v {
	case gosnmp.Version1:
		return "SNMP V1"
	case gosnmp.Version2c:
		return "SNMP V2c"
	case gosnmp.Version3:
		return "SNMP V3"
	default:
		return "Unknown"
	}
}

func getAuthProtocolString(p gosnmp.SnmpV3AuthProtocol) string {
	switch p {
	case gosnmp.MD5:
		return "MD5"
	case gosnmp.SHA:
		return "SHA"
	default:
		return "NoAuth"
	}
}

func getPrivProtocolString(p gosnmp.SnmpV3PrivProtocol) string {
	switch p {
	case gosnmp.DES:
		return "DES"
	case gosnmp.AES:
		return "AES"
	default:
		return "NoPriv"
	}
}
