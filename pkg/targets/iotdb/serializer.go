package iotdb

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/apache/iotdb-client-go/client"
	"github.com/timescale/tsbs/pkg/data"
	"github.com/timescale/tsbs/pkg/targets/iotdb/precision"
)

// Serializer writes a Point in a serialized form for IoTDB
type Serializer struct {
	BasicPath          string // e.g. "root.sg" is basic path of "root.sg.device". default : "root"
	BasicPathLevel     int32  // e.g. 0 for "root", 1 for "root.device"
	TimestampPrecision precision.Unit

	hostNameMap    map[string]bool
	completeTagMap map[string]bool
}

const defaultBufSize = 4096

func (s *Serializer) Serialize(p *data.Point, w io.Writer) error {
	if s.hostNameMap == nil {
		s.hostNameMap = make(map[string]bool)
	}
	if s.completeTagMap == nil {
		s.completeTagMap = make(map[string]bool)
	}

	buf := make([]byte, 0, defaultBufSize)
	hostname := "unknown"
	hasPrimaryKey := false
	hasNilTag := false
	tagKeys := p.TagKeys()
	tagValues := p.TagValues()
	for i, v := range tagValues {
		if v == nil {
			hasNilTag = true
		}
		if keyStr := string(tagKeys[i]); keyStr == "hostname" || keyStr == "name" {
			hasPrimaryKey = true
			if v != nil {
				hostname = v.(string)
			} else {
				hostname = ""
			}
		}
	}

	if !(hasPrimaryKey && hostname == "") {
		entityKey := string(p.MeasurementName()) + "." + hostname
		shouldEmitTags := false
		if !hasNilTag {
			if !s.completeTagMap[entityKey] {
				shouldEmitTags = true
				s.hostNameMap[entityKey] = true
				s.completeTagMap[entityKey] = true
			}
		} else if !s.hostNameMap[entityKey] {
			shouldEmitTags = true
			s.hostNameMap[entityKey] = true
		}

		if shouldEmitTags {
			buf = append(buf, []byte(fmt.Sprintf("0,%s,%s,tag", p.MeasurementName(), hostname))...)
			for i, v := range tagValues {
				if v == nil {
					continue
				}
				keyStr := tagKeys[i]
				valueInStrByte, datatype := IotdbFormat(v)
				if datatype == client.TEXT {
					tagStr := fmt.Sprintf(",'%s'='%s'", keyStr, string(valueInStrByte))
					buf = append(buf, []byte(tagStr)...)
				} else {
					tagStr := fmt.Sprintf(",%s=", keyStr)
					buf = append(buf, []byte(tagStr)...)
					buf = append(buf, valueInStrByte...)
				}
			}
			buf = append(buf, '\n')
		}
	}

	buf = append(buf, []byte(fmt.Sprintf("1,%s,%s,", modifyHostname(string(p.MeasurementName())), hostname))...)
	buf = strconv.AppendInt(buf, s.TimestampPrecision.Unix(*p.Timestamp()), 10)

	fieldValues := p.FieldValues()
	for _, v := range fieldValues {
		valueInStrByte, _ := IotdbFormat(v)
		buf = append(buf, ',')
		buf = append(buf, valueInStrByte...)
	}

	buf = append(buf, '\n')
	_, err := w.Write(buf)

	return err
}

// modifyHostnames makes sure IP address can appear in the path.
// Node names in path can NOT contain "." unless enclosing it within either single quote (') or double quote (").
// In this case, quotes are recognized as part of the node name to avoid ambiguity.
func modifyHostname(hostname string) string {
	if strings.Contains(hostname, ".") {
		if !(hostname[:1] == "`" && hostname[len(hostname)-1:] == "`") {
			// not modified yet
			hostname = "`" + hostname + "`"
		}
	}
	return hostname
}

// IotdbFormat Utility function for appending various data types to a byte string
func IotdbFormat(v interface{}) ([]byte, client.TSDataType) {
	switch v.(type) {
	case uint:
		return []byte(strconv.FormatInt(int64(v.(uint)), 10)), client.INT64
	case uint32:
		return []byte(strconv.FormatInt(int64(v.(uint32)), 10)), client.INT64
	case uint64:
		return []byte(strconv.FormatInt(int64(v.(uint64)), 10)), client.INT64
	case int:
		return []byte(strconv.FormatInt(int64(v.(int)), 10)), client.INT64
	case int32:
		return []byte(strconv.FormatInt(int64(v.(int32)), 10)), client.INT32
	case int64:
		return []byte(strconv.FormatInt(int64(v.(int64)), 10)), client.INT64
	case float64:
		// Why -1 ?
		// From Golang source on genericFtoa (called by AppendFloat): 'Negative precision means "only as much as needed to be exact."'
		// Using this instead of an exact number for precision ensures we preserve the precision passed in to the function, allowing us
		// to use different precision for different use cases.
		return []byte(strconv.FormatFloat(float64(v.(float64)), 'f', -1, 64)), client.DOUBLE
	case float32:
		return []byte(strconv.FormatFloat(float64(v.(float32)), 'f', -1, 32)), client.FLOAT
	case bool:
		return []byte(strconv.FormatBool(v.(bool))), client.BOOLEAN
	case string:
		return []byte(v.(string)), client.TEXT
	case nil:
		return []byte(""), client.UNKNOWN
	default:
		panic(fmt.Sprintf("unknown field type for %#v", v))
	}
}
