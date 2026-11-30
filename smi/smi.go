package smi

import (
	"embed"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gosnmp/gosnmp"
	"github.com/sleepinggenius2/gosmi"
	"github.com/sleepinggenius2/gosmi/types"
)

//go:embed native/*
var fs embed.FS

type NodeDetails struct {
	Syntax  string
	DefVal  string
	Indexes string
}

type MibNode struct {
	Name        string
	OID         string
	Label       string // Pre-calculated for performance
	Description string
	SourceMib   string
	Access      string
	Syntax      string
	Type        string
	Details     *NodeDetails
	IsOpen      bool
	Children    []*MibNode
}

var (
	RootNode   *MibNode
	smiMutex   sync.Mutex
	TreeMutex  sync.RWMutex
	tempMibDir string
)

func Init() {
	smiMutex.Lock()
	defer smiMutex.Unlock()

	gosmi.Init()

	tempMibDir, _ = os.MkdirTemp("", "go-mibs-*")

	entries, err := fs.ReadDir("native")
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				content, _ := fs.ReadFile("native/" + entry.Name())
				_ = os.WriteFile(filepath.Join(tempMibDir, entry.Name()), content, 0644)
			}
		}
	}

	gosmi.AppendPath(tempMibDir)

	_, _ = gosmi.LoadModule("SNMPv2-SMI")
	_, _ = gosmi.LoadModule("SNMPv2-TC")
	_, _ = gosmi.LoadModule("SNMPv2-CONF")
	_, _ = gosmi.LoadModule("SNMPv2-MIB")
	_, _ = gosmi.LoadModule("IF-MIB")

	mibPaths, err := GetCustomMibs()
	if err == nil {
		for _, path := range mibPaths {
			log.Printf("Load %s", path)
			if loadErr := loadFromFileInternal(path); loadErr != nil {
				log.Printf("Failed to load cached MIB %s: %v", path, loadErr)
			}
		}
	}

	rebuildTreeLocked()
}

// Cleanup removes the temporary MIB directory created during Init.
func Cleanup() {
	smiMutex.Lock()
	defer smiMutex.Unlock()
	if tempMibDir != "" {
		_ = os.RemoveAll(tempMibDir)
		tempMibDir = ""
	}
}

func loadFromFileInternal(filePath string) error {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return err
	}

	moduleName, err := extractModuleName(absPath)
	if err != nil {
		return fmt.Errorf("cannot read module name: %w", err)
	}

	log.Printf("Loading file: %s (%s)", filePath, moduleName)

	if tempMibDir == "" {
		tempMibDir, _ = os.MkdirTemp("", "go-mibs-*")
	}

	gosmi.AppendPath(tempMibDir)
	gosmi.AppendPath(filepath.Dir(absPath))

	content, err := os.ReadFile(absPath)
	if err != nil {
		return err
	}

	idealPath := filepath.Join(tempMibDir, moduleName)
	if err := os.WriteFile(idealPath, content, 0644); err != nil {
		return err
	}

	if _, err := gosmi.LoadModule(moduleName); err != nil {
		_ = os.Remove(idealPath)
		return fmt.Errorf("failed to parse MIB module %s: %w", moduleName, err)
	}

	return nil
}

func LoadFromFile(filePath string, cached bool) error {
	smiMutex.Lock()
	defer smiMutex.Unlock()

	err := loadFromFileInternal(filePath)
	if err != nil {
		return err
	}

	if !cached {
		PushCustomMib(filePath)
	}

	rebuildTreeLocked()
	return nil
}

func extractModuleName(filePath string) (string, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(b), "\n")
	var words []string

	for _, line := range lines {
		if idx := strings.Index(line, "--"); idx != -1 {
			line = line[:idx]
		}
		words = append(words, strings.Fields(line)...)
	}

	for i, w := range words {
		if w == "DEFINITIONS" && i > 0 {
			return words[i-1], nil
		}
	}

	return "", fmt.Errorf("cannot find DEFINITIONS keyword")
}

func ExtractNodeDetails(node gosmi.SmiNode) NodeDetails {
	var details NodeDetails

	if node.Type != nil {
		details.Syntax = node.Type.Name

		if len(node.Type.Ranges) > 0 {
			var ranges []string
			for _, r := range node.Type.Ranges {
				ranges = append(ranges, fmt.Sprintf("%v..%v", r.MinValue, r.MaxValue))
			}
			details.Syntax += fmt.Sprintf(" { %s }", strings.Join(ranges, " | "))
		}

		if node.Type.Enum != nil && len(node.Type.Enum.Values) > 0 {
			var enums []string
			for _, e := range node.Type.Enum.Values {
				enums = append(enums, fmt.Sprintf("%s(%v)", e.Name, e.Value))
			}
			details.Syntax += fmt.Sprintf(" { %s }", strings.Join(enums, ", "))
		}
	}

	raw := node.GetRaw()
	if raw != nil {
		if raw.Value.Value != nil {
			details.DefVal = fmt.Sprintf("%v", raw.Value.Value)
		}

		if raw.IndexKind == types.IndexUnknown || raw.IndexKind == types.IndexAugment {
			var idxNames []string
			for _, idxNode := range node.GetIndex() {
				idxNames = append(idxNames, idxNode.Name)
			}
			details.Indexes = strings.Join(idxNames, ", ")
		}
	}

	return details
}

func rebuildTreeLocked() {
	localNodeMap := make(map[string]*MibNode)

	for _, mod := range gosmi.GetLoadedModules() {
		for _, n := range mod.GetNodes() {
			oidStr := n.Oid.String()
			if _, exists := localNodeMap[oidStr]; !exists {
				typeStr := ""
				if n.Type != nil {
					typeStr = n.Type.Name
				}

				details := ExtractNodeDetails(n)

				localNodeMap[oidStr] = &MibNode{
					Name:        n.Name,
					OID:         oidStr,
					Label:       fmt.Sprintf("%s##%s", n.Name, oidStr),
					Access:      n.Access.String(),
					SourceMib:   mod.Name,
					Description: n.Description,
					Type:        typeStr,
					Details:     &details,
				}
			}
		}
	}

	newRoot := &MibNode{Name: "Root", OID: "", Label: "Root##root"}

	for oidStr, node := range localNodeMap {
		parentOid := getParentOID(oidStr)
		if parentNode, exists := localNodeMap[parentOid]; exists {
			parentNode.Children = append(parentNode.Children, node)
		} else {
			newRoot.Children = append(newRoot.Children, node)
		}
	}

	for _, child := range newRoot.Children {
		flattenBaseOIDs(child)
	}

	sortTree(newRoot)

	TreeMutex.Lock()
	RootNode = newRoot
	TreeMutex.Unlock()
}

func flattenBaseOIDs(node *MibNode) {
	if node == nil {
		return
	}

	for len(node.Children) == 1 {
		single := node.Children[0]
		cleanOID := strings.TrimPrefix(single.OID, ".")

		if cleanOID != "1" && cleanOID != "1.3" && cleanOID != "1.3.6" && cleanOID != "1.3.6.1" {
			break
		}

		node.Name = node.Name + "." + single.Name
		node.OID = single.OID
		node.Label = fmt.Sprintf("%s##%s", node.Name, node.OID)
		node.Description = single.Description
		node.Type = single.Type
		node.Children = single.Children
	}

	for _, child := range node.Children {
		flattenBaseOIDs(child)
	}
}

func getParentOID(oid string) string {
	parent, _, ok := strings.CutLast(oid, ".")
	if !ok {
		return ""
	}
	return parent
}

func compareOID(oid1, oid2 string) bool {
	parts1 := strings.Split(strings.TrimPrefix(oid1, "."), ".")
	parts2 := strings.Split(strings.TrimPrefix(oid2, "."), ".")

	for i := 0; i < len(parts1) && i < len(parts2); i++ {
		n1, err1 := strconv.Atoi(parts1[i])
		n2, err2 := strconv.Atoi(parts2[i])
		if err1 == nil && err2 == nil {
			if n1 != n2 {
				return n1 < n2
			}
		} else {
			if parts1[i] != parts2[i] {
				return parts1[i] < parts2[i]
			}
		}
	}
	return len(parts1) < len(parts2)
}

func sortTree(node *MibNode) {
	if node == nil {
		return
	}

	sort.Slice(node.Children, func(i, j int) bool {
		return compareOID(node.Children[i].OID, node.Children[j].OID)
	})

	for _, child := range node.Children {
		sortTree(child)
	}
}

func GetOidInfo(identifier string) (*gosmi.SmiNode, error) {
	trimmed := strings.TrimSpace(identifier)
	if trimmed == "" {
		return nil, fmt.Errorf("empty OID or identifier")
	}

	node, err := gosmi.GetNode(trimmed)
	if err == nil {
		return &node, nil
	}

	oidType, oidErr := types.OidFromString(trimmed)
	if oidErr == nil {
		node, err = gosmi.GetNodeByOID(oidType)
		if err == nil {
			return &node, nil
		}
	}

	return nil, err
}

// ResolveToOID converts a raw numeric OID, a MIB symbol name (e.g. "sysDescr"),
// or a MIB symbol with instance suffix (e.g. "sysDescr.0", "ifDescr.1") into a numeric OID.
func ResolveToOID(identifier string) (string, error) {
	trimmed := strings.TrimSpace(identifier)
	if trimmed == "" {
		return "", fmt.Errorf("empty OID or identifier")
	}

	if _, err := types.OidFromString(trimmed); err == nil {
		return "." + strings.TrimPrefix(trimmed, "."), nil
	}

	if node, err := gosmi.GetNode(trimmed); err == nil {
		return "." + strings.TrimPrefix(node.Oid.String(), "."), nil
	}

	if base, suffix, ok := strings.Cut(trimmed, "."); ok && base != "" && suffix != "" {
		if _, suffixErr := types.OidFromString(suffix); suffixErr == nil {
			if node, err := gosmi.GetNode(base); err == nil {
				return "." + strings.TrimPrefix(node.Oid.String(), ".") + "." + suffix, nil
			}
		}
	}

	return "", fmt.Errorf("cannot resolve identifier %q to OID", identifier)
}

// FormatPDUValue formats an SNMP PDU value using MIB type/enum metadata when available,
// falling back to readable ASCII, hex, or scalar formatting for unknown OIDs.
func FormatPDUValue(pdu *gosnmp.SnmpPDU, node *gosmi.SmiNode) string {
	if pdu == nil || pdu.Value == nil {
		return ""
	}

	if node != nil && node.Type != nil {
		formatted := node.FormatValue(pdu.Value).String()
		if formatted != "" {
			return formatted
		}
	}

	switch v := pdu.Value.(type) {
	case []byte:
		return formatOctetString(v)
	case net.IP:
		return v.String()
	default:
		switch pdu.Type {
		case gosnmp.TimeTicks:
			ticks := gosnmp.ToBigInt(pdu.Value).Int64()
			d := (ticks * 10)
			secs := d / 1000
			days := secs / 86400
			hours := (secs % 86400) / 3600
			mins := (secs % 3600) / 60
			remSecs := secs % 60
			if days > 0 {
				return fmt.Sprintf("%dd %02d:%02d:%02d (%d)", days, hours, mins, remSecs, ticks)
			}
			return fmt.Sprintf("%02d:%02d:%02d (%d)", hours, mins, remSecs, ticks)
		case gosnmp.ObjectIdentifier:
			if s, ok := pdu.Value.(string); ok {
				if resolved, err := GetOidInfo(s); err == nil && resolved != nil {
					return fmt.Sprintf("%s (%s)", resolved.Name, s)
				}
				return s
			}
		}
		return fmt.Sprintf("%v", v)
	}
}

func formatOctetString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	printable := true
	for _, ch := range b {
		if ch == '\n' || ch == '\r' || ch == '\t' {
			continue
		}
		if ch < 32 || ch > 126 {
			printable = false
			break
		}
	}
	if printable {
		return string(b)
	}
	if len(b) == 6 {
		return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b[0], b[1], b[2], b[3], b[4], b[5])
	}
	return "0x" + strings.ToUpper(hex.EncodeToString(b))
}
