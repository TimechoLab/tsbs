package iotdb

import (
	"bytes"
	"testing"

	"github.com/apache/iotdb-client-go/client"
	"github.com/stretchr/testify/require"
	"github.com/timescale/tsbs/pkg/data"
	"github.com/timescale/tsbs/pkg/data/serialize"
)

func TestIotdbFormat(t *testing.T) {
	cases := []struct {
		description  string
		input        interface{}
		expectedByte []byte
		expectedType client.TSDataType
	}{
		{
			description:  "boolean true",
			input:        interface{}(true),
			expectedByte: []byte("true"),
			expectedType: client.BOOLEAN,
		},
		{
			description:  "boolean false",
			input:        interface{}(false),
			expectedByte: []byte("false"),
			expectedType: client.BOOLEAN,
		},
		{
			description:  "int32 -1",
			input:        interface{}(int32(-1)),
			expectedByte: []byte("-1"),
			expectedType: client.INT32,
		},
		{
			description:  "int64 2147483648",
			input:        interface{}(int64(2147483648)),
			expectedByte: []byte("2147483648"),
			expectedType: client.INT64,
		},
		{
			description:  "int64 9223372036854775801",
			input:        interface{}(int64(9223372036854775801)),
			expectedByte: []byte("9223372036854775801"),
			expectedType: client.INT64,
		},
		{
			description:  "float32 0.1",
			input:        interface{}(float32(0.1)),
			expectedByte: []byte("0.1"),
			expectedType: client.FLOAT,
		},
		{
			description:  "float64 0.12345678901234567890123456",
			input:        interface{}(float64(0.12345678901234567890123456)),
			expectedByte: []byte("0.12345678901234568"),
			expectedType: client.DOUBLE,
		},
	}
	for _, c := range cases {
		t.Run(c.description, func(t *testing.T) {
			actualByte, actualType := IotdbFormat(c.input)
			require.EqualValues(t, c.expectedByte, actualByte)
			require.EqualValues(t, c.expectedType, actualType)
		})
	}

}

func TestSerialize_normal(t *testing.T) {
	cases := []struct {
		description string
		inputPoint  *data.Point
		expected    string
	}{
		{
			description: "a regular point ",
			inputPoint:  serialize.TestPointDefault(),
			expected:    "0,cpu,host_0,tag,'hostname'='host_0','region'='eu-west-1','datacenter'='eu-west-1b'\n1,cpu,host_0,1451606400000,38.24311829\n",
		},
		{
			description: "a regular Point using int as value",
			inputPoint:  serialize.TestPointInt(),
			expected:    "1,cpu,host_0,1451606400000,38\n",
		},
		{
			description: "a regular Point with multiple fields",
			inputPoint:  serialize.TestPointMultiField(),
			expected:    "1,cpu,host_0,1451606400000,5000000000,38,38.24311829\n",
		},
		{
			description: "a Point with no tags",
			inputPoint:  serialize.TestPointNoTags(),
			expected:    "0,cpu,unknown,tag\n1,cpu,unknown,1451606400000,38.24311829\n",
		},
	}
	ps := &Serializer{
		BasicPath:      "root",
		BasicPathLevel: 0,
	}
	for _, c := range cases {
		t.Run(c.description, func(t *testing.T) {
			b := new(bytes.Buffer)
			err := ps.Serialize(c.inputPoint, b)
			require.NoError(t, err)
			actual := b.String()

			require.EqualValues(t, c.expected, actual)
		})
	}

}

func TestSerialize_nonDefaultBasicPath(t *testing.T) {
	cases := []struct {
		description    string
		inputPoint     *data.Point
		BasicPath      string
		BasicPathLevel int32
		expected       string
	}{
		{
			description:    "a regular point ",
			inputPoint:     serialize.TestPointDefault(),
			BasicPath:      "root.sg",
			BasicPathLevel: 1,
			expected:       "0,cpu,host_0,tag,'hostname'='host_0','region'='eu-west-1','datacenter'='eu-west-1b'\n1,cpu,host_0,1451606400000,38.24311829\n",
		},
		{
			description:    "a regular Point using int as value",
			inputPoint:     serialize.TestPointInt(),
			BasicPath:      "root.ln",
			BasicPathLevel: 1,
			expected:       "1,cpu,host_0,1451606400000,38\n",
		},
		{
			description:    "a regular Point with multiple fields",
			inputPoint:     serialize.TestPointMultiField(),
			BasicPath:      "root.db.abc",
			BasicPathLevel: 2,
			expected:       "1,cpu,host_0,1451606400000,5000000000,38,38.24311829\n",
		},
		{
			description:    "a Point with no tags",
			inputPoint:     serialize.TestPointNoTags(),
			BasicPath:      "root",
			BasicPathLevel: 0,
			expected:       "0,cpu,unknown,tag\n1,cpu,unknown,1451606400000,38.24311829\n",
		},
	}
	ps := &Serializer{}
	for _, c := range cases {
		t.Run(c.description, func(t *testing.T) {
			ps.BasicPath = c.BasicPath
			ps.BasicPathLevel = c.BasicPathLevel
			b := new(bytes.Buffer)
			err := ps.Serialize(c.inputPoint, b)
			require.NoError(t, err)
			actual := b.String()

			require.EqualValues(t, c.expected, actual)
		})
	}

}

func TestSerialize_IoT(t *testing.T) {
	ts := serialize.TestPointDefault().Timestamp()

	makeIoTPoint := func(name interface{}, fleet interface{}, fuel interface{}, load interface{}, status interface{}) *data.Point {
		p := data.NewPoint()
		p.SetMeasurementName([]byte("diagnostics"))
		p.SetTimestamp(ts)
		p.AppendTag([]byte("name"), name)
		p.AppendTag([]byte("fleet"), fleet)
		p.AppendTag([]byte("load_capacity"), float32(2000))
		p.AppendField([]byte("fuel_state"), fuel)
		p.AppendField([]byte("current_load"), load)
		p.AppendField([]byte("status"), status)
		return p
	}

	ps := &Serializer{TimestampPrecision: "ns"}

	// First point has nil fleet tag and nil field -> emits partial tag line and empty field slot
	b := new(bytes.Buffer)
	err := ps.Serialize(makeIoTPoint("truck_0", nil, 0.8, nil, int64(1)), b)
	require.NoError(t, err)
	require.Equal(t,
		"0,diagnostics,truck_0,tag,'name'='truck_0',load_capacity=2000\n1,diagnostics,truck_0,1451606400000000000,0.8,,1\n",
		b.String(),
	)

	// Second point has complete tags -> emits complete tag line
	b.Reset()
	err = ps.Serialize(makeIoTPoint("truck_0", "East", 0.7, 1500.0, int64(0)), b)
	require.NoError(t, err)
	require.Equal(t,
		"0,diagnostics,truck_0,tag,'name'='truck_0','fleet'='East',load_capacity=2000\n1,diagnostics,truck_0,1451606400000000000,0.7,1500,0\n",
		b.String(),
	)

	// Third point has complete tags again -> no duplicate tag line
	b.Reset()
	err = ps.Serialize(makeIoTPoint("truck_0", "East", 0.6, 1500.0, nil), b)
	require.NoError(t, err)
	require.Equal(t,
		"1,diagnostics,truck_0,1451606400000000000,0.6,1500,\n",
		b.String(),
	)

	// Point with nil name tag -> no tag line, empty entity ID
	b.Reset()
	err = ps.Serialize(makeIoTPoint(nil, "East", 0.5, 1000.0, int64(2)), b)
	require.NoError(t, err)
	require.Equal(t,
		"1,diagnostics,,1451606400000000000,0.5,1000,2\n",
		b.String(),
	)
}
