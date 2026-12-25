package main

import (
	"fmt"
	"strings"

	v2client "github.com/apache/iotdb-client-go/v2/client"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
)

type tableDBCreator struct {
	session   v2client.ITableSession
	loadToSCV bool
}

func (d *tableDBCreator) Init() {
	if !loaderConfig.DoLoad || d.loadToSCV {
		return
	}
	cfg := v2ClientConfig
	cfg.Database = ""
	var err error
	d.session, err = v2client.NewTableSession(&cfg, false, timeoutInMs)
	if err != nil {
		errMsg := fmt.Sprintf("IoTDB table dbCreator init error, session is not open: %v\n", err)
		errMsg = errMsg + fmt.Sprintf("timeout setting: %d ms", timeoutInMs)
		fatal(errMsg)
		return
	}
	// Check before the loader can drop an existing database.
	if err := iotdb.CheckTableTimestampPrecision(d.session, int64(timeoutInMs), timestampPrecision); err != nil {
		d.Close()
		fatal("IoTDB table precision check failed: %v", err)
	}
}

func (d *tableDBCreator) DBExists(dbName string) bool {
	if d.loadToSCV {
		return false
	}
	timeout := int64(timeoutInMs)
	ds, err := d.session.ExecuteQueryStatement("SHOW DATABASES", &timeout)
	if err != nil {
		fatal("DBExists (table) error: %v", err)
		return false
	}
	defer ds.Close()

	for {
		next, err := ds.Next()
		if err != nil {
			fatal("DBExists (table) iterate error: %v", err)
			return false
		}
		if !next {
			break
		}
		name, err := ds.GetStringByIndex(1)
		if err != nil {
			continue
		}
		if strings.EqualFold(name, dbName) {
			return true
		}
	}
	return false
}

func (d *tableDBCreator) CreateDB(dbName string) error {
	if d.loadToSCV {
		return nil
	}
	return d.session.ExecuteNonQueryStatement(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s", dbName))
}

func (d *tableDBCreator) RemoveOldDB(dbName string) error {
	if d.loadToSCV {
		return nil
	}
	return d.session.ExecuteNonQueryStatement(fmt.Sprintf("DROP DATABASE IF EXISTS %s", dbName))
}

func (d *tableDBCreator) Close() {
	if d.session != nil {
		_ = d.session.Close()
	}
}
