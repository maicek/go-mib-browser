package gui

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/gosnmp/gosnmp"
	"github.com/maicek/go-mib-browser/smi"
	"github.com/sleepinggenius2/gosmi"
	"github.com/sqweek/dialog"
	"golang.design/x/clipboard"
)

type ResultItem struct {
	MibNode        *gosmi.SmiNode
	PDU            *gosnmp.SnmpPDU
	DisplayName    string
	OID            string
	TypeName       string
	FormattedValue string
}

type MainResultTable struct {
	lock    *sync.Mutex
	Results []ResultItem
}

var (
	mainResultTable = &MainResultTable{
		lock:    &sync.Mutex{},
		Results: make([]ResultItem, 0),
	}
	resultsFilter string
)

func (m *MainResultTable) AddResult(p *gosnmp.SnmpPDU) {
	if p == nil {
		return
	}
	m.lock.Lock()
	defer m.lock.Unlock()

	node, err := smi.GetOidInfo(p.Name)
	if err != nil {
		node = nil
	}

	displayName := p.Name
	if node != nil && node.Name != "" {
		nodeOID := "." + strings.TrimPrefix(node.Oid.String(), ".")
		pduOID := "." + strings.TrimPrefix(p.Name, ".")
		suffix := strings.TrimPrefix(pduOID, nodeOID)
		displayName = node.Name + suffix
	}

	m.Results = append(m.Results, ResultItem{
		MibNode:        node,
		PDU:            p,
		DisplayName:    displayName,
		OID:            p.Name,
		TypeName:       p.Type.String(),
		FormattedValue: smi.FormatPDUValue(p, node),
	})
}

func (m *MainResultTable) Clear() {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.Results = make([]ResultItem, 0)
}

func (m *MainResultTable) sortLocked(colIdx int16, ascending bool) {
	sort.SliceStable(m.Results, func(i, j int) bool {
		a, b := m.Results[i], m.Results[j]
		var less bool
		switch colIdx {
		case 0:
			less = a.DisplayName < b.DisplayName
		case 1:
			less = a.OID < b.OID
		case 2:
			less = a.TypeName < b.TypeName
		case 3:
			less = a.FormattedValue < b.FormattedValue
		default:
			less = a.OID < b.OID
		}
		if ascending {
			return less
		}
		return !less
	})
}

func exportResultsCSV(items []ResultItem) {
	go func() {
		filePath, err := dialog.File().
			Title("Export Results as CSV").
			Filter("CSV", "csv").
			Save()
		if err != nil || filePath == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(filePath), ".csv") {
			filePath += ".csv"
		}

		f, err := os.Create(filePath)
		if err != nil {
			SetStatus("Failed to export CSV: "+err.Error(), true)
			return
		}
		defer f.Close()

		w := csv.NewWriter(f)
		_ = w.Write([]string{"Name", "OID", "Type", "Value"})
		for _, item := range items {
			_ = w.Write([]string{item.DisplayName, item.OID, item.TypeName, item.FormattedValue})
		}
		w.Flush()
		if wErr := w.Error(); wErr != nil {
			SetStatus("Failed to write CSV: "+wErr.Error(), true)
			return
		}
		SetStatus("Exported CSV to "+filePath, false)
	}()
}

func exportResultsJSON(items []ResultItem) {
	go func() {
		filePath, err := dialog.File().
			Title("Export Results as JSON").
			Filter("JSON", "json").
			Save()
		if err != nil || filePath == "" {
			return
		}
		if !strings.HasSuffix(strings.ToLower(filePath), ".json") {
			filePath += ".json"
		}

		type jsonRow struct {
			Name  string `json:"name"`
			OID   string `json:"oid"`
			Type  string `json:"type"`
			Value string `json:"value"`
		}
		out := make([]jsonRow, 0, len(items))
		for _, item := range items {
			out = append(out, jsonRow{
				Name:  item.DisplayName,
				OID:   item.OID,
				Type:  item.TypeName,
				Value: item.FormattedValue,
			})
		}

		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			SetStatus("Failed to encode JSON: "+err.Error(), true)
			return
		}
		if err := os.WriteFile(filePath, data, 0644); err != nil {
			SetStatus("Failed to write JSON: "+err.Error(), true)
			return
		}
		SetStatus("Exported JSON to "+filePath, false)
	}()
}

func RenderResultsWindow() {
	flags := imgui.WindowFlagsMenuBar

	imgui.BeginV("Results", nil, flags)

	if imgui.BeginMenuBar() {
		if imgui.BeginMenu("Tools") {
			if imgui.MenuItemBool("Clear") {
				mainResultTable.Clear()
				SetStatus("Results cleared", false)
			}
			if imgui.MenuItemBool("Export CSV...") {
				mainResultTable.lock.Lock()
				snap := append([]ResultItem(nil), mainResultTable.Results...)
				mainResultTable.lock.Unlock()
				exportResultsCSV(snap)
			}
			if imgui.MenuItemBool("Export JSON...") {
				mainResultTable.lock.Lock()
				snap := append([]ResultItem(nil), mainResultTable.Results...)
				mainResultTable.lock.Unlock()
				exportResultsJSON(snap)
			}
			imgui.EndMenu()
		}

		imgui.EndMenuBar()
	}

	imgui.SetNextItemWidth(260)
	imgui.InputTextWithHint("##results_filter", "Filter results (name, OID, value)...", &resultsFilter, imgui.InputTextFlagsNone, nil)
	imgui.SameLine()
	if imgui.Button("Clear##clear_results_filter") {
		resultsFilter = ""
	}
	imgui.Separator()

	tableFlags := imgui.TableFlagsSortable |
		imgui.TableFlagsResizable |
		imgui.TableFlagsBorders |
		imgui.TableFlagsRowBg |
		imgui.TableFlagsScrollY

	if imgui.BeginTableV("Result table", 4, tableFlags, imgui.Vec2{X: 0, Y: 0}, 0.0) {
		imgui.TableSetupScrollFreeze(0, 1)
		imgui.TableSetupColumn("Name")
		imgui.TableSetupColumn("OID")
		imgui.TableSetupColumn("Type")
		imgui.TableSetupColumn("Value")
		imgui.TableHeadersRow()

		mainResultTable.lock.Lock()

		if sortSpecs := imgui.TableGetSortSpecs(); sortSpecs != nil && sortSpecs.SpecsDirty() && sortSpecs.SpecsCount() > 0 {
			spec := sortSpecs.Specs()
			if spec != nil {
				mainResultTable.sortLocked(spec.ColumnIndex(), spec.SortDirection() == imgui.SortDirectionAscending)
			}
			sortSpecs.SetSpecsDirty(false)
		}

		filterLower := strings.ToLower(strings.TrimSpace(resultsFilter))
		for idx, item := range mainResultTable.Results {
			if filterLower != "" &&
				!strings.Contains(strings.ToLower(item.DisplayName), filterLower) &&
				!strings.Contains(strings.ToLower(item.OID), filterLower) &&
				!strings.Contains(strings.ToLower(item.FormattedValue), filterLower) {
				continue
			}

			imgui.TableNextRow()
			imgui.TableSetColumnIndex(0)
			imgui.SelectableBoolV(fmt.Sprintf("%s##row_%d", item.DisplayName, idx), false, imgui.SelectableFlagsSpanAllColumns, imgui.Vec2{X: 0, Y: 0})

			if imgui.BeginPopupContextItem() {
				if clipboardSupported && imgui.MenuItemBool("Copy OID") {
					clipboard.Write(clipboard.FmtText, []byte(item.OID))
					SetStatus("Copied OID "+item.OID, false)
				}
				if clipboardSupported && imgui.MenuItemBool("Copy Value") {
					clipboard.Write(clipboard.FmtText, []byte(item.FormattedValue))
					SetStatus("Copied value for "+item.DisplayName, false)
				}
				if imgui.MenuItemBool("Get again") {
					oid := item.OID
					go mainResultTable.Get(oid)
				}
				imgui.EndPopup()
			}

			imgui.TableSetColumnIndex(1)
			imgui.Text(item.OID)
			imgui.TableSetColumnIndex(2)
			imgui.Text(item.TypeName)
			imgui.TableSetColumnIndex(3)
			imgui.Text(item.FormattedValue)
		}

		mainResultTable.lock.Unlock()
		imgui.EndTable()
	}

	imgui.End()
}
