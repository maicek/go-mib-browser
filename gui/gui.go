package gui

import (
	"embed"
	"strings"
	"unsafe"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/maicek/go-mib-browser/smi"
	"github.com/sleepinggenius2/gosmi"
	"golang.design/x/clipboard"
)

//go:embed fonts/Roboto.ttf
var fontFs embed.FS

var (
	clipboardSupported = false
	mibSearchQuery     string
)

func InitFont() {
	io := imgui.CurrentIO()

	loadedFontBytes, err := fontFs.ReadFile("fonts/Roboto.ttf")
	if err != nil {
		panic("Cannot read font file: " + err.Error())
	}

	fontConfig := imgui.NewFontConfig()
	fontConfig.SetFontDataOwnedByAtlas(false)

	ranges := io.Fonts().GlyphRangesDefault()
	fontPtr := uintptr(unsafe.Pointer(&loadedFontBytes[0]))
	fontDataSize := int32(len(loadedFontBytes))

	io.Fonts().AddFontFromMemoryTTFV(
		fontPtr,
		fontDataSize,
		16.0,
		fontConfig,
		ranges,
	)
}

func Init() {
	err := clipboard.Init()
	if err == nil {
		clipboardSupported = true
	}
}

// RenderGui renders all panels as free-floating windows (lib mode).
func RenderGui() {
	RenderMibTree()
	RenderLoadedMibs()
	RenderNodeDetails()
	RenderResultsWindow()
	RenderToolbox()
}

// ─── MIB Tree ────────────────────────────────────────────────────────────────

func RenderMibTree() {
	imgui.SetNextWindowSizeConstraints(imgui.Vec2{X: 300, Y: -1}, imgui.Vec2{X: 800, Y: -1})

	imgui.BeginV("MIB Tree##treeview", nil, 0)

	imgui.SetNextItemWidth(-60)
	imgui.InputTextWithHint("##mib_tree_search", "Filter MIB tree (name, OID, description)...", &mibSearchQuery, imgui.InputTextFlagsNone, nil)
	imgui.SameLine()
	if imgui.Button("Clear##clear_mib_search") {
		mibSearchQuery = ""
	}
	imgui.Separator()

	smi.TreeMutex.RLock()
	root := smi.RootNode
	smi.TreeMutex.RUnlock()

	if root != nil {
		query := strings.ToLower(strings.TrimSpace(mibSearchQuery))
		RenderMibNode(root, query)
	} else {
		imgui.TextDisabled("No MIB loaded. Use Loaded MIB's to load a file.")
	}
	imgui.End()
}

// ─── Loaded MIBs ─────────────────────────────────────────────────────────────

func RenderLoadedMibs() {
	imgui.Begin("Loaded MIB's##mibloader")
	renderLoadedMibsContent()
	imgui.End()
}

func renderLoadedMibsContent() {
	if imgui.Button("  Load MIB file  ") {
		openFilePicker()
	}
	imgui.Spacing()
	imgui.Separator()
	imgui.Spacing()

	mods := gosmi.GetLoadedModules()
	if len(mods) == 0 {
		imgui.TextDisabled("No modules loaded.")
		return
	}

	if imgui.TreeNodeExStrV("Loaded modules", imgui.TreeNodeFlagsDefaultOpen) {
		for _, mod := range mods {
			imgui.BulletText(mod.Name)
		}
		imgui.TreePop()
	}
}

// ─── Node Details ─────────────────────────────────────────────────────────────

func RenderNodeDetails() {
	imgui.Begin("Node Details##nodedetails")
	renderNodeDetailsContent()
	imgui.End()
}

func renderNodeDetailsContent() {
	if SelectedNode == nil {
		imgui.TextDisabled("Select a node from the tree.")
		return
	}

	n := SelectedNode

	imgui.PushStyleColorVec4(imgui.ColText, imgui.Vec4{X: 0.46, Y: 0.70, Z: 1.00, W: 1.00})
	imgui.Text(n.Name)
	imgui.PopStyleColor()

	imgui.Spacing()

	imgui.TextDisabled("OID")
	imgui.SameLine()
	imgui.Text(n.OID)
	if clipboardSupported {
		imgui.SameLine()
		if imgui.Button("Copy##copy_oid") {
			clipboard.Write(clipboard.FmtText, []byte(n.OID))
			SetStatus("Copied OID "+n.OID, false)
		}
	}

	if n.SourceMib != "" {
		imgui.TextDisabled("MIB:")
		imgui.SameLine()
		imgui.Text(n.SourceMib)
	}

	if n.Access != "" {
		imgui.TextDisabled("Access:")
		imgui.SameLine()
		imgui.Text(n.Access)
	}

	if n.Type != "" {
		imgui.TextDisabled("Type")
		imgui.SameLine()
		imgui.Text(n.Type)
	}

	if n.Details != nil {
		if n.Details.DefVal != "" {
			imgui.TextDisabled("Default")
			imgui.SameLine()
			imgui.Text(n.Details.DefVal)
		}

		if n.Details.Indexes != "" {
			imgui.TextDisabled("Indexes")
			imgui.SameLine()
			imgui.Text(n.Details.Indexes)
		}

		if n.Details.Syntax != "" {
			imgui.TextDisabled("Syntax")
			imgui.SameLine()

			imgui.TextWrapped(n.Details.Syntax)

			if clipboardSupported {
				imgui.SameLine()
				if imgui.Button("Copy##copy_syntax") {
					clipboard.Write(clipboard.FmtText, []byte(n.Details.Syntax))
					SetStatus("Copied syntax for "+n.Name, false)
				}
			}
		}
	}

	if n.Description != "" {
		imgui.Spacing()
		imgui.Separator()
		imgui.Spacing()
		imgui.TextWrapped(n.Description)
	}
}
