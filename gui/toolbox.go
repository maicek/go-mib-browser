package gui

import (
	"github.com/AllenDang/cimgui-go/imgui"
)

var oidInput string

func SetOIDInput(oid string) {
	oidInput = oid
}

func RenderToolbox() {
	flags := imgui.WindowFlags(0)
	flags |= imgui.WindowFlagsNoCollapse

	imgui.BeginV("Toolbox##toolbox", nil, flags)

	RenderDeviceToolbox()

	imgui.Separator()

	imgui.SetNextItemWidth(260)
	if imgui.InputTextWithHint("##oid_input", "OID or MIB symbol (e.g. sysDescr.0)", &oidInput, imgui.InputTextFlagsEnterReturnsTrue, nil) {
		if oidInput != "" {
			go mainResultTable.Get(oidInput)
		}
	}
	imgui.SameLine()
	if imgui.Button("Get") && oidInput != "" {
		target := oidInput
		go mainResultTable.Get(target)
	}
	imgui.SameLine()
	if imgui.Button("Walk") && oidInput != "" {
		target := oidInput
		go mainResultTable.Walk(target)
	}
	if IsWalking() {
		imgui.SameLine()
		imgui.PushStyleColorVec4(imgui.ColButton, imgui.Vec4{X: 0.65, Y: 0.18, Z: 0.18, W: 1.0})
		if imgui.Button("Stop Walk") {
			StopWalk()
		}
		imgui.PopStyleColor()
	}

	msg, isErr := GetStatus()
	if isErr {
		imgui.TextColored(imgui.Vec4{X: 0.95, Y: 0.40, Z: 0.40, W: 1.0}, msg)
	} else {
		imgui.TextDisabled(msg)
	}

	imgui.End()
}
