package gui

import (
	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/maicek/go-mib-browser/codegen"
	"golang.design/x/clipboard"
)

var (
	generatedCodeCache string
	lastSelectedOID    string
	lastImportPath     string
	codegenImportPath  = codegen.DefaultSnmpImportPath
)

func renderCodegenContent() {
	if SelectedNode == nil {
		imgui.TextDisabled("Select a node from the tree.")
		return
	}

	imgui.SetNextItemWidth(260)
	imgui.InputTextWithHint("SNMP Import##codegen_import", codegen.DefaultSnmpImportPath, &codegenImportPath, imgui.InputTextFlagsNone, nil)

	if SelectedNode.OID != lastSelectedOID || codegenImportPath != lastImportPath {
		generatedCodeCache = codegen.GenerateGoCodeForNode(SelectedNode.OID, codegen.Options{
			SnmpImportPath: codegenImportPath,
		})
		lastSelectedOID = SelectedNode.OID
		lastImportPath = codegenImportPath
	}

	if generatedCodeCache == "" {
		imgui.TextDisabled("Could not generate code for the selected node.")
		return
	}

	if clipboardSupported {
		if imgui.Button("Copy Code to Clipboard") {
			clipboard.Write(clipboard.FmtText, []byte(generatedCodeCache))
			SetStatus("Copied generated Go code for "+SelectedNode.Name, false)
		}
	}

	imgui.Spacing()

	size := imgui.Vec2{X: -1, Y: -1}
	imgui.InputTextMultiline("##codegen_output", &generatedCodeCache, size, imgui.InputTextFlagsReadOnly, nil)
}
