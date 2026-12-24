package iotdb

import (
	"fmt"
	"strconv"
	"strings"

	v2client "github.com/apache/iotdb-client-go/v2/client"
)

// SqlDialectTree and SqlDialectTable define the supported IoTDB SQL dialects.
const (
	SqlDialectTree  = "tree"
	SqlDialectTable = "table"
)

// TableFieldDef describes a single field column in an IoTDB table model table.
type TableFieldDef struct {
	Name     string
	DataType v2client.TSDataType
}

// TableSchema describes the schema of a TSBS table in IoTDB's relational table model:
// one primary TAG column (hostname for devops/cpu-only, name for iot),
// static ATTRIBUTE columns (all STRING), and measurement FIELD columns.
type TableSchema struct {
	TableName    string
	TagColumn    string
	AttrColumns  []string
	FieldColumns []TableFieldDef
}

var (
	devopsHostAttrColumns = []string{
		"region",
		"datacenter",
		"rack",
		"os",
		"arch",
		"team",
		"service",
		"service_version",
		"service_environment",
	}

	iotTruckAttrColumns = []string{
		"fleet",
		"driver",
		"model",
		"device_version",
		"load_capacity",
		"fuel_capacity",
		"nominal_fuel_consumption",
	}

	tableDiskFields = []string{
		"total",
		"free",
		"used",
		"used_percent",
		"inodes_total",
		"inodes_free",
		"inodes_used",
	}

	tableMemFields = []string{
		"total",
		"available",
		"used",
		"free",
		"cached",
		"buffered",
		"used_percent",
		"available_percent",
		"buffered_percent",
	}

	iotReadingsFields = []string{
		"latitude",
		"longitude",
		"elevation",
		"velocity",
		"heading",
		"grade",
		"fuel_consumption",
	}

	tableSchemas   = make(map[string]*TableSchema)
	cpuSingleTable *TableSchema
)

func init() {
	makeInt64Fields := func(names []string) []TableFieldDef {
		defs := make([]TableFieldDef, len(names))
		for i, n := range names {
			defs[i] = TableFieldDef{Name: n, DataType: v2client.INT64}
		}
		return defs
	}
	makeDoubleFields := func(names []string) []TableFieldDef {
		defs := make([]TableFieldDef, len(names))
		for i, n := range names {
			defs[i] = TableFieldDef{Name: n, DataType: v2client.DOUBLE}
		}
		return defs
	}
	appendAttrs := func(base []string, extra ...string) []string {
		out := make([]string, 0, len(base)+len(extra))
		out = append(out, base...)
		out = append(out, extra...)
		return out
	}

	// DevOps / CPU-Only / CPU-Single tables
	tableSchemas["cpu"] = &TableSchema{
		TableName:    "cpu",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns),
		FieldColumns: makeInt64Fields(cpuFields),
	}
	cpuSingleTable = &TableSchema{
		TableName:    "cpu",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns),
		FieldColumns: makeInt64Fields(cpuFields[:1]),
	}
	tableSchemas["diskio"] = &TableSchema{
		TableName:    "diskio",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns, "serial"),
		FieldColumns: makeInt64Fields(diskioFields),
	}
	tableSchemas["disk"] = &TableSchema{
		TableName:    "disk",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns, "path", "fstype"),
		FieldColumns: makeInt64Fields(tableDiskFields),
	}
	tableSchemas["kernel"] = &TableSchema{
		TableName:    "kernel",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns),
		FieldColumns: makeInt64Fields(kernelFields),
	}

	memDefs := make([]TableFieldDef, len(tableMemFields))
	for i, f := range tableMemFields {
		if f == "used_percent" || f == "available_percent" || f == "buffered_percent" {
			memDefs[i] = TableFieldDef{Name: f, DataType: v2client.DOUBLE}
		} else {
			memDefs[i] = TableFieldDef{Name: f, DataType: v2client.INT64}
		}
	}
	tableSchemas["mem"] = &TableSchema{
		TableName:    "mem",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns),
		FieldColumns: memDefs,
	}
	tableSchemas["net"] = &TableSchema{
		TableName:    "net",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns, "interface"),
		FieldColumns: makeInt64Fields(netFields),
	}
	tableSchemas["nginx"] = &TableSchema{
		TableName:    "nginx",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns, "port", "server"),
		FieldColumns: makeInt64Fields(nginxFields),
	}
	tableSchemas["postgresl"] = &TableSchema{
		TableName:    "postgresl",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns),
		FieldColumns: makeInt64Fields(postgreslFields),
	}
	tableSchemas["redis"] = &TableSchema{
		TableName:    "redis",
		TagColumn:    "hostname",
		AttrColumns:  appendAttrs(devopsHostAttrColumns, "port", "server"),
		FieldColumns: makeInt64Fields(redisFields),
	}

	// IoT tables
	tableSchemas["readings"] = &TableSchema{
		TableName:    "readings",
		TagColumn:    "name",
		AttrColumns:  appendAttrs(iotTruckAttrColumns),
		FieldColumns: makeDoubleFields(iotReadingsFields),
	}
	tableSchemas["diagnostics"] = &TableSchema{
		TableName:   "diagnostics",
		TagColumn:   "name",
		AttrColumns: appendAttrs(iotTruckAttrColumns),
		FieldColumns: []TableFieldDef{
			{Name: "fuel_state", DataType: v2client.DOUBLE},
			{Name: "current_load", DataType: v2client.DOUBLE},
			{Name: "status", DataType: v2client.INT64},
		},
	}
}

// GetTableSchema returns the table model schema for the given measurement/table name.
// When fieldCount == 1 for "cpu", it returns the cpu-single schema (only usage_user).
func GetTableSchema(tableName string, fieldCount int) (*TableSchema, error) {
	if tableName == "cpu" && fieldCount == 1 {
		return cpuSingleTable, nil
	}
	schema, ok := tableSchemas[tableName]
	if !ok {
		return nil, fmt.Errorf("unknown IoTDB table schema for measurement %q", tableName)
	}
	if fieldCount > 0 && fieldCount != len(schema.FieldColumns) {
		return nil, fmt.Errorf("field count mismatch for table %q: got %d, want %d", tableName, fieldCount, len(schema.FieldColumns))
	}
	return schema, nil
}

// SQLTypeName returns the IoTDB Table SQL data type name for a v2 TSDataType.
func SQLTypeName(dt v2client.TSDataType) string {
	switch dt {
	case v2client.BOOLEAN:
		return "BOOLEAN"
	case v2client.INT32:
		return "INT32"
	case v2client.INT64:
		return "INT64"
	case v2client.FLOAT:
		return "FLOAT"
	case v2client.DOUBLE:
		return "DOUBLE"
	case v2client.TEXT:
		return "TEXT"
	case v2client.STRING:
		return "STRING"
	default:
		panic(fmt.Sprintf("unsupported IoTDB table data type: %v", dt))
	}
}

// CreateTableSQL generates the IoTDB table model CREATE TABLE IF NOT EXISTS DDL statement.
func (s *TableSchema) CreateTableSQL() string {
	cols := make([]string, 0, 1+len(s.AttrColumns)+len(s.FieldColumns))
	cols = append(cols, fmt.Sprintf("%s STRING TAG", s.TagColumn))
	for _, attr := range s.AttrColumns {
		cols = append(cols, fmt.Sprintf("%s STRING ATTRIBUTE", attr))
	}
	for _, f := range s.FieldColumns {
		cols = append(cols, fmt.Sprintf("%s %s FIELD", f.Name, SQLTypeName(f.DataType)))
	}
	return fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (%s)", s.TableName, strings.Join(cols, ", "))
}

// NewDataTablet creates a relational Tablet containing only [TAG, FIELD...] columns
// for high-throughput writes once a device's attributes have already been registered.
func (s *TableSchema) NewDataTablet(maxRows int) (*v2client.Tablet, error) {
	n := 1 + len(s.FieldColumns)
	schemas := make([]*v2client.MeasurementSchema, 0, n)
	categories := make([]v2client.ColumnCategory, 0, n)

	schemas = append(schemas, &v2client.MeasurementSchema{
		Measurement: s.TagColumn,
		DataType:    v2client.STRING,
	})
	categories = append(categories, v2client.TAG)

	for _, f := range s.FieldColumns {
		schemas = append(schemas, &v2client.MeasurementSchema{
			Measurement: f.Name,
			DataType:    f.DataType,
		})
		categories = append(categories, v2client.FIELD)
	}
	return v2client.NewRelationalTablet(s.TableName, schemas, categories, maxRows)
}

// NewFullTablet creates a relational Tablet containing [TAG, ATTRIBUTE..., FIELD...] columns
// for registering a device's attributes alongside its data row.
func (s *TableSchema) NewFullTablet(maxRows int) (*v2client.Tablet, error) {
	n := 1 + len(s.AttrColumns) + len(s.FieldColumns)
	schemas := make([]*v2client.MeasurementSchema, 0, n)
	categories := make([]v2client.ColumnCategory, 0, n)

	schemas = append(schemas, &v2client.MeasurementSchema{
		Measurement: s.TagColumn,
		DataType:    v2client.STRING,
	})
	categories = append(categories, v2client.TAG)

	for _, attr := range s.AttrColumns {
		schemas = append(schemas, &v2client.MeasurementSchema{
			Measurement: attr,
			DataType:    v2client.STRING,
		})
		categories = append(categories, v2client.ATTRIBUTE)
	}

	for _, f := range s.FieldColumns {
		schemas = append(schemas, &v2client.MeasurementSchema{
			Measurement: f.Name,
			DataType:    f.DataType,
		})
		categories = append(categories, v2client.FIELD)
	}
	return v2client.NewRelationalTablet(s.TableName, schemas, categories, maxRows)
}

// ParseTagKVString parses the tag payload portion of a serialized type-0 line
// (e.g., "tag,'hostname'='host_0','region'='eu-west-1',load_capacity=2000")
// into a map of key -> value (with surrounding single quotes stripped).
func ParseTagKVString(payload string) map[string]string {
	attrs := make(map[string]string)
	if payload == "" {
		return attrs
	}
	parts := strings.Split(payload, ",")
	start := 0
	if len(parts) > 0 && parts[0] == "tag" {
		start = 1
	}
	for _, part := range parts[start:] {
		idx := strings.IndexByte(part, '=')
		if idx <= 0 {
			continue
		}
		k := strings.Trim(part[:idx], "'")
		v := strings.Trim(part[idx+1:], "'")
		attrs[k] = v
	}
	return attrs
}

// ParseTableFieldValue parses a serialized field string into a Go value suitable
// for v2client.Tablet.SetValueAt. Empty strings represent SQL NULL (nil).
func ParseTableFieldValue(dt v2client.TSDataType, s string) (interface{}, error) {
	if s == "" {
		return nil, nil
	}
	switch dt {
	case v2client.INT32:
		v, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return nil, err
		}
		return int32(v), nil
	case v2client.INT64:
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, err
		}
		return v, nil
	case v2client.FLOAT:
		v, err := strconv.ParseFloat(s, 32)
		if err != nil {
			return nil, err
		}
		return float32(v), nil
	case v2client.DOUBLE:
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, err
		}
		return v, nil
	case v2client.BOOLEAN:
		v, err := strconv.ParseBool(s)
		if err != nil {
			return nil, err
		}
		return v, nil
	case v2client.TEXT, v2client.STRING:
		return s, nil
	default:
		return nil, fmt.Errorf("unsupported table field datatype %v for value %q", dt, s)
	}
}
