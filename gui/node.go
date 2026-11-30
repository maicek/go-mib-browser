package gui

import (
	"fmt"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/maicek/go-mib-browser/smi"
	"golang.design/x/clipboard"
)

var SelectedNode *smi.MibNode

func nodeMatchesQuery(node *smi.MibNode, query string) (selfMatch bool, subtreeMatch bool) {
	if node == nil {
		return false, false
	}
	if query == "" {
		return true, true
	}

	if strings.Contains(strings.ToLower(node.Name), query) ||
		strings.Contains(strings.ToLower(node.OID), query) ||
		strings.Contains(strings.ToLower(node.Description), query) {
		selfMatch = true
	}

	for _, child := range node.Children {
		cSelf, cSub := nodeMatchesQuery(child, query)
		if cSelf || cSub {
			subtreeMatch = true
			break
		}
	}
	return selfMatch, subtreeMatch
}

func RenderMibNode(node *smi.MibNode, query string) {
	selfMatch, childMatch := nodeMatchesQuery(node, query)
	if query != "" && !selfMatch && !childMatch {
		return
	}

	flags := imgui.TreeNodeFlagsOpenOnArrow | imgui.TreeNodeFlagsSpanAvailWidth

	if len(node.Children) == 0 {
		flags |= imgui.TreeNodeFlagsLeaf
	}

	if SelectedNode != nil && SelectedNode.OID == node.OID {
		flags |= imgui.TreeNodeFlagsSelected
	}

	if query != "" && childMatch {
		imgui.SetNextItemOpenV(true, imgui.CondAlways)
	}

	if query != "" && selfMatch {
		imgui.PushStyleColorVec4(imgui.ColText, imgui.Vec4{X: 0.45, Y: 0.85, Z: 0.55, W: 1.0})
	}
	isOpen := imgui.TreeNodeExStrV(fmt.Sprintf("%s##%s", node.Name, node.OID), flags)
	if query != "" && selfMatch {
		imgui.PopStyleColor()
	}

	if query == "" {
		node.IsOpen = isOpen
	}

	if imgui.BeginPopupContextItem() {
		if imgui.MenuItemBool("Get") {
			go mainResultTable.Get(node.OID)
		}

		if imgui.MenuItemBool("Walk") {
			go mainResultTable.Walk(node.OID)
		}

		if clipboardSupported && imgui.MenuItemBool("Copy OID") {
			clipboard.Write(clipboard.FmtText, []byte(node.OID))
			SetStatus("Copied OID "+node.OID, false)
		}

		imgui.EndPopup()
	}

	if imgui.IsItemClicked() {
		SelectedNode = node
		if node.OID != "" {
			SetOIDInput(node.OID)
		}
	}

	if isOpen {
		if len(node.Children) > 0 {
			drawList := imgui.WindowDrawList()
			cursorPos := imgui.CursorScreenPos()

			lineX := cursorPos.X - 12.0
			lineStartY := cursorPos.Y - 4.0
			lineEndY := lineStartY

			lineColor := imgui.ColorConvertFloat4ToU32(imgui.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 0.6})
			halfHeight := imgui.TextLineHeight() / 2.0

			for _, child := range node.Children {
				cSelf, cSub := nodeMatchesQuery(child, query)
				if query != "" && !cSelf && !cSub {
					continue
				}

				childPos := imgui.CursorScreenPos()
				p1 := imgui.Vec2{X: lineX, Y: childPos.Y + halfHeight}
				p2 := imgui.Vec2{X: childPos.X - 4.0, Y: childPos.Y + halfHeight}
				drawList.AddLine(p1, p2, lineColor)
				lineEndY = p1.Y

				RenderMibNode(child, query)
			}

			pStart := imgui.Vec2{X: lineX, Y: lineStartY}
			pEnd := imgui.Vec2{X: lineX, Y: lineEndY}
			drawList.AddLine(pStart, pEnd, lineColor)
		}

		imgui.TreePop()
	}
}
