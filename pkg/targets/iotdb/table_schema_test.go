package iotdb

import (
	"testing"

	v2client "github.com/apache/iotdb-client-go/v2/client"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

func TestGetTableSchemaAndDDL(t *testing.T) {
	// CPU 10 fields
	cpuSchema, err := GetTableSchema("cpu", 10)
	require.NoError(t, err)
	require.Equal(t, "hostname", cpuSchema.TagColumn)
	require.Len(t, cpuSchema.AttrColumns, 9)
	require.Len(t, cpuSchema.FieldColumns, 10)
	require.Contains(t, cpuSchema.CreateTableSQL(), "CREATE TABLE IF NOT EXISTS cpu (hostname STRING TAG, region STRING ATTRIBUTE")
	require.Contains(t, cpuSchema.CreateTableSQL(), "usage_user INT64 FIELD")

	// CPU single field
	cpuSingle, err := GetTableSchema("cpu", 1)
	require.NoError(t, err)
	require.Len(t, cpuSingle.FieldColumns, 1)
	require.Equal(t, "usage_user", cpuSingle.FieldColumns[0].Name)

	// All remaining devops tables
	devopsCounts := map[string]int{
		"diskio":    7,
		"disk":      7,
		"kernel":    6,
		"mem":       9,
		"net":       8,
		"nginx":     7,
		"postgresl": 16,
		"redis":     31,
	}
	for tbl, cnt := range devopsCounts {
		s, err := GetTableSchema(tbl, cnt)
		require.NoError(t, err, "table %s", tbl)
		require.Equal(t, "hostname", s.TagColumn)
		require.Len(t, s.FieldColumns, cnt)
		dt, err := s.NewDataTablet(10)
		require.NoError(t, err)
		require.NotNil(t, dt)
		ft, err := s.NewFullTablet(10)
		require.NoError(t, err)
		require.NotNil(t, ft)
	}

	// IoT tables
	readings, err := GetTableSchema("readings", 7)
	require.NoError(t, err)
	require.Equal(t, "name", readings.TagColumn)
	require.Equal(t, iotTruckAttrColumns, readings.AttrColumns)
	require.Contains(t, readings.CreateTableSQL(), "load_capacity STRING ATTRIBUTE")
	require.Contains(t, readings.CreateTableSQL(), "nominal_fuel_consumption STRING ATTRIBUTE")
	require.Contains(t, readings.CreateTableSQL(), "velocity DOUBLE FIELD")

	diagnostics, err := GetTableSchema("diagnostics", 3)
	require.NoError(t, err)
	require.Equal(t, "name", diagnostics.TagColumn)
	require.Contains(t, diagnostics.CreateTableSQL(), "fuel_state DOUBLE FIELD")
	require.Contains(t, diagnostics.CreateTableSQL(), "current_load DOUBLE FIELD")
	require.Contains(t, diagnostics.CreateTableSQL(), "status INT64 FIELD")

	// Unknown table error
	_, err = GetTableSchema("nonexistent", 1)
	require.Error(t, err)
}

func TestParseTagKVString(t *testing.T) {
	kv := ParseTagKVString("tag,'name'='truck_0','fleet'='East','driver'='Derek',load_capacity=2000,fuel_capacity=200,nominal_fuel_consumption=15")
	require.Equal(t, map[string]string{
		"name":                     "truck_0",
		"fleet":                    "East",
		"driver":                   "Derek",
		"load_capacity":            "2000",
		"fuel_capacity":            "200",
		"nominal_fuel_consumption": "15",
	}, kv)
}

func TestParseTableFieldValue(t *testing.T) {
	v, err := ParseTableFieldValue(v2client.DOUBLE, "")
	require.NoError(t, err)
	require.Nil(t, v)

	v, err = ParseTableFieldValue(v2client.DOUBLE, "12.5")
	require.NoError(t, err)
	require.Equal(t, float64(12.5), v)

	v, err = ParseTableFieldValue(v2client.INT64, "42")
	require.NoError(t, err)
	require.Equal(t, int64(42), v)

	v, err = ParseTableFieldValue(v2client.INT32, "7")
	require.NoError(t, err)
	require.Equal(t, int32(7), v)
}

func TestTargetSpecificFlagsDefaultSqlDialect(t *testing.T) {
	fs := pflag.NewFlagSet("iotdb", pflag.ContinueOnError)
	NewTarget().TargetSpecificFlags("", fs)
	dialect, err := fs.GetString("sql-dialect")
	require.NoError(t, err)
	require.Equal(t, SqlDialectTable, dialect)
}
