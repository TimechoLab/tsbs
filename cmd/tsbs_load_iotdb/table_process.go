package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	v2client "github.com/apache/iotdb-client-go/v2/client"
	"github.com/timescale/tsbs/pkg/targets"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
)

type entityTagEntry struct {
	attrs   map[string]string
	version uint64
}

// entityTagStore stores static tags/attributes parsed from serialized type-0 lines
// in the single-threaded scanner so all concurrent loader workers can access them safely.
type entityTagStore struct {
	mu      sync.RWMutex
	entries map[string]*entityTagEntry
}

func newEntityTagStore() *entityTagStore {
	return &entityTagStore{
		entries: make(map[string]*entityTagEntry),
	}
}

func (s *entityTagStore) Upsert(tableName, entityID, payload string) {
	parsed := iotdb.ParseTagKVString(payload)
	if len(parsed) == 0 {
		return
	}
	key := tableName + "." + entityID
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, exists := s.entries[key]
	merged := make(map[string]string, len(parsed))
	if exists {
		for k, v := range prev.attrs {
			merged[k] = v
		}
	}
	changed := !exists
	for k, v := range parsed {
		if oldV, ok := merged[k]; !ok || oldV != v {
			merged[k] = v
			changed = true
		}
	}
	if !changed {
		return
	}
	ver := uint64(1)
	if exists {
		ver = prev.version + 1
	}
	s.entries[key] = &entityTagEntry{
		attrs:   merged,
		version: ver,
	}
}

func (s *entityTagStore) Get(key string) (map[string]string, uint64, bool) {
	s.mu.RLock()
	entry, ok := s.entries[key]
	s.mu.RUnlock()
	if !ok {
		return nil, 0, false
	}
	return entry.attrs, entry.version, true
}

// sharedTableState coordinates one-time table creation and per-device attribute
// registration across all concurrent workers in a single tsbs_load_iotdb run.
type sharedTableState struct {
	createMu      sync.Mutex
	createdTables map[string]*iotdb.TableSchema

	regMu              sync.Mutex
	registeredVersions map[string]uint64
}

func newSharedTableState() *sharedTableState {
	return &sharedTableState{
		createdTables:      make(map[string]*iotdb.TableSchema),
		registeredVersions: make(map[string]uint64),
	}
}

func (s *sharedTableState) ensureTable(session v2client.ITableSession, tableName string, fieldCount int) (*iotdb.TableSchema, error) {
	s.createMu.Lock()
	defer s.createMu.Unlock()
	if schema, ok := s.createdTables[tableName]; ok {
		return schema, nil
	}
	schema, err := iotdb.GetTableSchema(tableName, fieldCount)
	if err != nil {
		return nil, err
	}
	ddl := schema.CreateTableSQL()
	if err := session.ExecuteNonQueryStatement(ddl); err != nil {
		return nil, fmt.Errorf("failed to execute DDL %q: %w", ddl, err)
	}
	s.createdTables[tableName] = schema
	return schema, nil
}

// claimRegistration atomically claims attribute registration for (key, ver).
// Returns true iff this worker is responsible for writing attributes at version ver.
func (s *sharedTableState) claimRegistration(key string, ver uint64) bool {
	s.regMu.Lock()
	defer s.regMu.Unlock()
	if s.registeredVersions[key] >= ver {
		return false
	}
	s.registeredVersions[key] = ver
	return true
}

type tableProcessor struct {
	numWorker  int
	dbName     string
	tabletSize int
	loadToSCV  bool
	storeTags  bool

	tagStore   *entityTagStore
	tableState *sharedTableState

	session         v2client.ITableSession
	schemas         map[string]*iotdb.TableSchema
	dataTablets     map[string]*v2client.Tablet
	fullTablets     map[string]*v2client.Tablet
	localRegistered map[string]uint64
}

func (p *tableProcessor) Init(numWorker int, doLoad, hashWorkers bool) {
	p.numWorker = numWorker
	if !doLoad || p.loadToSCV {
		return
	}
	p.schemas = make(map[string]*iotdb.TableSchema)
	p.dataTablets = make(map[string]*v2client.Tablet)
	p.fullTablets = make(map[string]*v2client.Tablet)
	p.localRegistered = make(map[string]uint64)

	cfg := v2ClientConfig
	cfg.Database = p.dbName
	var err error
	p.session, err = v2client.NewTableSession(&cfg, false, timeoutInMs)
	if err != nil {
		errMsg := fmt.Sprintf("IoTDB table processor init error, session is not open: %v, ", err)
		errMsg = errMsg + fmt.Sprintf("timeout setting: %d ms\n", timeoutInMs)
		fatal(errMsg)
	}
}

func (p *tableProcessor) getSchema(tableName string, fieldCount int) *iotdb.TableSchema {
	if schema, ok := p.schemas[tableName]; ok {
		return schema
	}
	schema, err := p.tableState.ensureTable(p.session, tableName, fieldCount)
	if err != nil {
		fatal("ensureTable error: %v", err)
	}
	p.schemas[tableName] = schema
	return schema
}

func (p *tableProcessor) getDataTablet(schema *iotdb.TableSchema) *v2client.Tablet {
	tablet, ok := p.dataTablets[schema.TableName]
	if !ok {
		var err error
		tablet, err = schema.NewDataTablet(p.tabletSize)
		if err != nil {
			fatal("NewDataTablet(%s) error: %v", schema.TableName, err)
		}
		p.dataTablets[schema.TableName] = tablet
	}
	return tablet
}

func (p *tableProcessor) getFullTablet(schema *iotdb.TableSchema) *v2client.Tablet {
	tablet, ok := p.fullTablets[schema.TableName]
	if !ok {
		var err error
		tablet, err = schema.NewFullTablet(p.tabletSize)
		if err != nil {
			fatal("NewFullTablet(%s) error: %v", schema.TableName, err)
		}
		p.fullTablets[schema.TableName] = tablet
	}
	return tablet
}

func (p *tableProcessor) flushTablet(tablet *v2client.Tablet) {
	if tablet.RowSize == 0 {
		return
	}
	if err := p.session.Insert(tablet); err != nil {
		fatal("IoTDB table Insert(tablet) error: %v", err)
	}
	tablet.Reset()
}

func (p *tableProcessor) ProcessBatch(b targets.Batch, doLoad bool) (metricCount, rowCount uint64) {
	batch := b.(*iotdbBatch)
	metricCount = batch.metricsCnt
	rowCount = uint64(batch.rowCnt)

	if !doLoad {
		batch.Reset()
		return metricCount, rowCount
	}
	if p.loadToSCV {
		batch.Reset()
		return 0, 0
	}

	for device, values := range batch.m {
		dotIdx := strings.IndexByte(device, '.')
		if dotIdx <= 0 {
			fatal("invalid device key %q", device)
		}
		tableName := device[:dotIdx]
		entityID := device[dotIdx+1:]

		var tagVal interface{}
		if entityID != "" {
			tagVal = entityID
		}

		for _, value := range values {
			splits := strings.Split(value, ",")
			if len(splits) < 2 {
				continue
			}
			if splits[0] == "tag" {
				// Already captured by entityTagStore in scanner
				continue
			}

			timestamp, err := strconv.ParseInt(splits[0], 10, 64)
			if err != nil {
				fatal("parse timestamp error: %q, %v", splits[0], err)
			}
			fieldStrs := splits[1:]
			schema := p.getSchema(tableName, len(fieldStrs))

			var needAttrs bool
			var attrs map[string]string
			if p.storeTags && entityID != "" && len(schema.AttrColumns) > 0 {
				if a, ver, ok := p.tagStore.Get(device); ok {
					if p.localRegistered[device] < ver {
						if p.tableState.claimRegistration(device, ver) {
							needAttrs = true
							attrs = a
						}
						p.localRegistered[device] = ver
					}
				}
			}

			if needAttrs {
				tablet := p.getFullTablet(schema)
				rowIdx := tablet.RowSize
				tablet.SetTimestamp(timestamp, rowIdx)
				if err := tablet.SetValueAt(tagVal, 0, rowIdx); err != nil {
					fatal("fullTablet SetValueAt tag error: %v", err)
				}
				for i, attrCol := range schema.AttrColumns {
					var attrVal interface{}
					if v, ok := attrs[attrCol]; ok {
						attrVal = v
					}
					if err := tablet.SetValueAt(attrVal, 1+i, rowIdx); err != nil {
						fatal("fullTablet SetValueAt attr %s error: %v", attrCol, err)
					}
				}
				fieldOffset := 1 + len(schema.AttrColumns)
				for cIdx, f := range schema.FieldColumns {
					nv, err := iotdb.ParseTableFieldValue(f.DataType, fieldStrs[cIdx])
					if err != nil {
						fatal("parse field %s value %q error: %v", f.Name, fieldStrs[cIdx], err)
					}
					if err := tablet.SetValueAt(nv, fieldOffset+cIdx, rowIdx); err != nil {
						fatal("fullTablet SetValueAt field %s error: %v", f.Name, err)
					}
				}
				tablet.RowSize++
				if tablet.RowSize >= p.tabletSize {
					p.flushTablet(tablet)
				}
			} else {
				tablet := p.getDataTablet(schema)
				rowIdx := tablet.RowSize
				tablet.SetTimestamp(timestamp, rowIdx)
				if err := tablet.SetValueAt(tagVal, 0, rowIdx); err != nil {
					fatal("dataTablet SetValueAt tag error: %v", err)
				}
				for cIdx, f := range schema.FieldColumns {
					nv, err := iotdb.ParseTableFieldValue(f.DataType, fieldStrs[cIdx])
					if err != nil {
						fatal("parse field %s value %q error: %v", f.Name, fieldStrs[cIdx], err)
					}
					if err := tablet.SetValueAt(nv, 1+cIdx, rowIdx); err != nil {
						fatal("dataTablet SetValueAt field %s error: %v", f.Name, err)
					}
				}
				tablet.RowSize++
				if tablet.RowSize >= p.tabletSize {
					if ft, ok := p.fullTablets[schema.TableName]; ok && ft.RowSize > 0 {
						p.flushTablet(ft)
					}
					p.flushTablet(tablet)
				}
			}
		}
	}

	// Flush attribute registration tablets at end of batch so device metadata is promptly persisted.
	for _, tablet := range p.fullTablets {
		p.flushTablet(tablet)
	}

	batch.Reset()
	return metricCount, rowCount
}

func (p *tableProcessor) Close(doLoad bool) {
	if !doLoad || p.loadToSCV || p.session == nil {
		return
	}
	for _, tablet := range p.fullTablets {
		p.flushTablet(tablet)
	}
	for _, tablet := range p.dataTablets {
		p.flushTablet(tablet)
	}
	_ = p.session.Close()
}
