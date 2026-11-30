package codegen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/maicek/go-mib-browser/smi"
	"github.com/sleepinggenius2/gosmi"
	"github.com/sleepinggenius2/gosmi/types"
)

const (
	DefaultSnmpImportPath  = "pl.globit/nms/snmp"
	DefaultUtilsImportPath = "pl.globit/nms/utils"
)

type Options struct {
	SnmpImportPath  string
	UtilsImportPath string
}

type enumVal struct {
	Name  string
	Value int64
}

func (o Options) normalized() Options {
	if strings.TrimSpace(o.SnmpImportPath) == "" {
		o.SnmpImportPath = DefaultSnmpImportPath
	}
	if strings.TrimSpace(o.UtilsImportPath) == "" {
		o.UtilsImportPath = DefaultUtilsImportPath
	}
	return o
}

func GenerateGoCodeForNode(oid string, opts ...Options) string {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	opt = opt.normalized()

	node, err := smi.GetOidInfo(oid)
	if err != nil || node == nil {
		return ""
	}

	var isTableOrRow bool
	var rowNode gosmi.SmiNode

	if node.Kind == types.NodeTable {
		rowNode = node.GetRow()
		isTableOrRow = true
	} else if node.Kind == types.NodeRow {
		rowNode = *node
		isTableOrRow = true
	}

	if isTableOrRow {
		return generateTableCode(rowNode, opt)
	}

	return generateGroupCode(*node, opt)
}

func usesStringTableKey(indices []gosmi.SmiNode) bool {
	if len(indices) > 1 {
		return true
	}
	if len(indices) == 1 {
		idx := indices[0]
		if idx.Type == nil {
			return true
		}
		switch idx.Type.BaseType {
		case types.BaseTypeOctetString, types.BaseTypeObjectIdentifier, types.BaseTypeBits:
			return true
		}
		nameLower := strings.ToLower(idx.Type.Name)
		if strings.Contains(nameLower, "mac") ||
			strings.Contains(nameLower, "physaddress") ||
			strings.Contains(nameLower, "ipaddress") ||
			strings.Contains(nameLower, "inetaddress") ||
			strings.Contains(nameLower, "string") {
			return true
		}
	}
	return false
}

func generateTableCode(rowNode gosmi.SmiNode, opt Options) string {
	indices := rowNode.GetIndex()
	isIndex := make(map[string]bool)
	for _, idxNode := range indices {
		isIndex[idxNode.Name] = true
	}

	cols := columnsOf(rowNode)
	commonPrefix := getCommonPrefix(cols)

	structNameExported := toCamelCase(rowNode.Name, true)
	structNameInternal := toCamelCase(rowNode.Name, false)
	packageName := goPackageName(rowNode.GetModule().Name)

	enumsToGen := make(map[string][]enumVal)
	var fields []string
	for _, col := range cols {
		cleaned := col.Name
		if commonPrefix != "" && strings.HasPrefix(col.Name, commonPrefix) {
			temp := col.Name[len(commonPrefix):]
			if len(temp) > 0 && !(temp[0] >= '0' && temp[0] <= '9') {
				cleaned = temp
			}
		}
		fieldName := toCamelCase(cleaned, true)
		if fieldName == "" {
			fieldName = toCamelCase(col.Name, true)
		}

		goType := getGoType(&col)

		if col.Type != nil && col.Type.Enum != nil && len(col.Type.Enum.Values) > 0 && col.Type.Name != "TruthValue" {
			enumTypeName := ""
			if col.Type.Name != "" && col.Type.Name != "INTEGER" && col.Type.Name != "Enum" && col.Type.Name != "Enumeration" {
				enumTypeName = toCamelCase(col.Type.Name, true)
			} else {
				enumTypeName = toCamelCase(col.Name, true)
			}
			goType = enumTypeName

			if _, exists := enumsToGen[enumTypeName]; !exists {
				var vals []enumVal
				for _, ev := range col.Type.Enum.Values {
					vals = append(vals, enumVal{Name: ev.Name, Value: ev.Value})
				}
				enumsToGen[enumTypeName] = vals
			}
		}

		var tag string
		if isIndex[col.Name] {
			tag = "index"
		} else {
			parentOid := strings.TrimPrefix(rowNode.Oid.String(), ".")
			childOid := strings.TrimPrefix(col.Oid.String(), ".")
			if strings.HasPrefix(childOid, parentOid+".") {
				tag = childOid[len(parentOid)+1:]
			} else {
				parts := strings.Split(childOid, ".")
				tag = parts[len(parts)-1]
			}
		}

		fields = append(fields, fmt.Sprintf("\t%s %s `snmp:\"%s\"`", fieldName, goType, tag))
	}

	stringKey := usesStringTableKey(indices)

	hasIndexField := false
	for _, f := range fields {
		if strings.Contains(f, "`snmp:\"index\"`") {
			hasIndexField = true
			break
		}
	}
	if !hasIndexField && len(isIndex) > 0 {
		var idxName string
		for _, idxNode := range indices {
			idxName = idxNode.Name
			break
		}
		cleanedIdx := idxName
		if commonPrefix != "" && strings.HasPrefix(idxName, commonPrefix) {
			temp := idxName[len(commonPrefix):]
			if len(temp) > 0 && !(temp[0] >= '0' && temp[0] <= '9') {
				cleanedIdx = temp
			}
		}
		fieldName := toCamelCase(cleanedIdx, true)
		if fieldName == "" {
			fieldName = "Index"
		}
		idxType := "int32"
		if stringKey {
			idxType = "string"
		} else if len(indices) > 0 {
			idxType = getGoType(&indices[0])
		}
		fields = append([]string{fmt.Sprintf("\t%s %s `snmp:\"index\"`", fieldName, idxType)}, fields...)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("package %s\n\n", packageName))
	sb.WriteString("import (\n")
	sb.WriteString(fmt.Sprintf("\tdevice_snmp %q\n", opt.SnmpImportPath))
	if stringKey {
		sb.WriteString(fmt.Sprintf("\t%q\n", opt.UtilsImportPath))
	}
	sb.WriteString(")\n\n")

	sb.WriteString(fmt.Sprintf("const %sOID = \"%s\"\n\n", structNameExported, strings.TrimPrefix(rowNode.Oid.String(), ".")))

	sb.WriteString(fmt.Sprintf("type %s struct {\n", structNameInternal))
	for _, field := range fields {
		sb.WriteString(field + "\n")
	}
	sb.WriteString("}\n\n")

	sb.WriteString(fmt.Sprintf("type %s = %s\n\n", structNameExported, structNameInternal))

	if stringKey {
		sb.WriteString(fmt.Sprintf("func Get%s(snmp *device_snmp.DeviceSnmp, idx string) (*%s, error) {\n", structNameExported, structNameInternal))
		sb.WriteString(fmt.Sprintf("\treturn utils.GetSNMPTableEntryWithStringKey[%s](snmp, %sOID, nil, idx)\n", structNameInternal, structNameExported))
		sb.WriteString("}\n\n")

		sb.WriteString(fmt.Sprintf("func Get%sTable(snmp *device_snmp.DeviceSnmp) (map[string]*%s, error) {\n", structNameExported, structNameInternal))
		sb.WriteString(fmt.Sprintf("\toids, err := snmp.BulkWalkAll(%sOID)\n", structNameExported))
		sb.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		sb.WriteString(fmt.Sprintf("\treturn utils.DecodeSNMPTableWithStringKey[%s](oids, %sOID)\n", structNameInternal, structNameExported))
		sb.WriteString("}\n")
	} else {
		sb.WriteString(fmt.Sprintf("func Get%s(snmp *device_snmp.DeviceSnmp, idx int) (*%s, error) {\n", structNameExported, structNameInternal))
		sb.WriteString(fmt.Sprintf("\treturn snmp.GetTableEntry[%s](%sOID, nil, idx)\n", structNameInternal, structNameExported))
		sb.WriteString("}\n\n")

		sb.WriteString(fmt.Sprintf("func Get%sTable(snmp *device_snmp.DeviceSnmp) (map[int]*%s, error) {\n", structNameExported, structNameInternal))
		sb.WriteString(fmt.Sprintf("\treturn snmp.WalkTable[%s](%sOID)\n", structNameInternal, structNameExported))
		sb.WriteString("}\n")
	}

	writeEnums(&sb, enumsToGen)

	return sb.String()
}

func generateGroupCode(node gosmi.SmiNode, opt Options) string {
	subtree := node.GetSubtree()
	var leaves []gosmi.SmiNode
	for _, child := range subtree {
		if child.Kind == types.NodeScalar || child.Kind == types.NodeColumn {
			leaves = append(leaves, child)
		}
	}

	if len(leaves) == 0 {
		leaves = []gosmi.SmiNode{node}
	}

	structNameExported := toCamelCase(node.Name, true) + "Group"
	structNameInternal := toCamelCase(node.Name, false) + "Group"
	packageName := goPackageName(node.GetModule().Name)

	enumsToGen := make(map[string][]enumVal)
	var fields []string
	for _, col := range leaves {
		fieldName := toCamelCase(col.Name, true)
		goType := getGoType(&col)

		if col.Type != nil && col.Type.Enum != nil && len(col.Type.Enum.Values) > 0 && col.Type.Name != "TruthValue" {
			enumTypeName := ""
			if col.Type.Name != "" && col.Type.Name != "INTEGER" && col.Type.Name != "Enum" && col.Type.Name != "Enumeration" {
				enumTypeName = toCamelCase(col.Type.Name, true)
			} else {
				enumTypeName = toCamelCase(col.Name, true)
			}
			goType = enumTypeName

			if _, exists := enumsToGen[enumTypeName]; !exists {
				var vals []enumVal
				for _, ev := range col.Type.Enum.Values {
					vals = append(vals, enumVal{Name: ev.Name, Value: ev.Value})
				}
				enumsToGen[enumTypeName] = vals
			}
		}

		tag := strings.TrimPrefix(col.Oid.String(), ".")
		fields = append(fields, fmt.Sprintf("\t%s %s `snmp:\"%s\"`", fieldName, goType, tag))
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("package %s\n\n", packageName))
	sb.WriteString("import (\n")
	sb.WriteString(fmt.Sprintf("\tdevice_snmp %q\n", opt.SnmpImportPath))
	sb.WriteString(fmt.Sprintf("\t%q\n", opt.UtilsImportPath))
	sb.WriteString(")\n\n")

	sb.WriteString(fmt.Sprintf("const %sOID = \"%s\"\n\n", structNameExported, strings.TrimPrefix(node.Oid.String(), ".")))

	sb.WriteString(fmt.Sprintf("type %s struct {\n", structNameInternal))
	for _, field := range fields {
		sb.WriteString(field + "\n")
	}
	sb.WriteString("}\n\n")

	sb.WriteString(fmt.Sprintf("type %s = %s\n\n", structNameExported, structNameInternal))

	sb.WriteString(fmt.Sprintf("func Get%s(snmp *device_snmp.DeviceSnmp) (*%s, error) {\n", structNameExported, structNameInternal))
	sb.WriteString(fmt.Sprintf("\treturn utils.GetSNMPTableEntry[%s](snmp, \"\", nil, 0)\n", structNameInternal))
	sb.WriteString("}\n")

	writeEnums(&sb, enumsToGen)

	return sb.String()
}

func writeEnums(sb *strings.Builder, enumsToGen map[string][]enumVal) {
	if len(enumsToGen) == 0 {
		return
	}
	sb.WriteString("\n// Enums\n")

	var names []string
	for name := range enumsToGen {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		vals := enumsToGen[name]
		sb.WriteString(fmt.Sprintf("\ntype %s int\n\n", name))
		sb.WriteString("const (\n")
		for _, v := range vals {
			valName := toCamelCase(v.Name, true)
			constName := name + valName
			sb.WriteString(fmt.Sprintf("\t%s %s = %d\n", constName, name, v.Value))
		}
		sb.WriteString(")\n")

		sb.WriteString(fmt.Sprintf("\nfunc (e %s) String() string {\n", name))
		sb.WriteString("\tswitch e {\n")
		for _, v := range vals {
			valName := toCamelCase(v.Name, true)
			constName := name + valName
			sb.WriteString(fmt.Sprintf("\tcase %s:\n", constName))
			sb.WriteString(fmt.Sprintf("\t	return %q\n", v.Name))
		}
		sb.WriteString("\t}\n")
		sb.WriteString("\treturn \"\"\n")
		sb.WriteString("}\n")

		sb.WriteString(fmt.Sprintf("\nfunc (e %s) ToString() string {\n", name))
		sb.WriteString("\treturn e.String()\n")
		sb.WriteString("}\n")
	}
}

func columnsOf(rowNode gosmi.SmiNode) []gosmi.SmiNode {
	_, columnOrder := rowNode.GetColumns()
	if len(columnOrder) > 0 {
		cols := make([]gosmi.SmiNode, 0, len(columnOrder))
		for _, colName := range columnOrder {
			col, err := gosmi.GetNode(colName)
			if err == nil {
				cols = append(cols, col)
			}
		}
		return cols
	}

	subtree := rowNode.GetSubtree()
	if len(subtree) > 1 {
		return subtree[1:]
	}
	return nil
}

func getCommonPrefix(cols []gosmi.SmiNode) string {
	if len(cols) == 0 {
		return ""
	}
	names := make([]string, len(cols))
	for i, col := range cols {
		names[i] = col.Name
	}
	prefix := names[0]
	for _, name := range names {
		for !strings.HasPrefix(name, prefix) {
			prefix = prefix[:len(prefix)-1]
			if len(prefix) == 0 {
				break
			}
		}
	}
	return prefix
}

func toCamelCase(s string, export bool) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	var parts []string
	curr := ""
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			curr += string(r)
		} else {
			if curr != "" {
				parts = append(parts, curr)
				curr = ""
			}
		}
	}
	if curr != "" {
		parts = append(parts, curr)
	}

	if len(parts) == 0 {
		return ""
	}

	res := ""
	for i, p := range parts {
		if i == 0 && !export {
			res += strings.ToLower(p[:1]) + p[1:]
		} else {
			res += strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return res
}

func getGoType(node *gosmi.SmiNode) string {
	if node.Type == nil {
		return "string"
	}
	if node.Type.Name == "TruthValue" {
		return "bool"
	}
	switch node.Type.BaseType {
	case types.BaseTypeUnsigned32:
		return "uint32"
	case types.BaseTypeInteger32:
		return "int32"
	case types.BaseTypeOctetString:
		return "string"
	case types.BaseTypeObjectIdentifier:
		return "string"
	case types.BaseTypeBits:
		return "string"
	case types.BaseTypeEnum:
		return "int"
	case types.BaseTypeInteger64:
		return "int64"
	case types.BaseTypeUnsigned64:
		return "uint64"
	default:
		return "string"
	}
}

func goPackageName(moduleName string) string {
	if moduleName == "" {
		return "mib"
	}
	name := strings.ToLower(moduleName)
	name = strings.ReplaceAll(name, "-", "_")
	name = strings.ReplaceAll(name, ".", "_")
	if strings.HasSuffix(name, "_mib") {
		return name
	}
	return name + "_mib"
}
