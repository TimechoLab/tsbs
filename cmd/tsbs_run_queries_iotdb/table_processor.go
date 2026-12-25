package main

import (
	"fmt"
	"log"
	"sync"
	"time"

	v2client "github.com/apache/iotdb-client-go/v2/client"
	"github.com/timescale/tsbs/pkg/query"
	"github.com/timescale/tsbs/pkg/targets/iotdb"
)

type tableProcessor struct {
	setup          *sync.Once
	session        v2client.ITableSession
	printResponses bool
}

func tableProcessorFactory() query.ProcessorCreate {
	var setup sync.Once
	return func() query.Processor { return &tableProcessor{setup: &setup} }
}

func (p *tableProcessor) Init(_ int) {
	p.printResponses = runner.DoPrintResponses()

	if sessionPoolSize <= 0 {
		cfg := v2ClientConfig
		var err error
		p.session, err = v2client.NewTableSession(&cfg, false, int(timeoutInMs))
		if err != nil {
			errMsg := fmt.Sprintf("table query processor init error, session is not open: %v\n", err)
			errMsg = errMsg + fmt.Sprintf("timeout setting: %d ms", timeoutInMs)
			log.Fatal(errMsg)
		}
	}

	// All workers wait for the precision check before running any queries.
	p.setup.Do(func() {
		session := p.session
		if sessionPoolSize > 0 {
			var err error
			session, err = tableSessionPool.GetSession()
			if err != nil {
				log.Fatalf("table sessionPool GetSession error: %v\n", err)
			}
			defer session.Close()
		}
		if err := iotdb.CheckTableTimestampPrecision(session, timeoutInMs, timestampPrecision); err != nil {
			log.Fatalf("IoTDB table precision check failed: %v", err)
		}
		if err := session.ExecuteNonQueryStatement("FLUSH"); err != nil {
			log.Printf("table flush warning: %v\n", err)
		}
	})
}

func (p *tableProcessor) ProcessQuery(q query.Query, _ bool) ([]*query.Stat, error) {
	iotdbQ := q.(*query.IoTDB)
	sql := string(iotdbQ.SqlQuery)
	if sql == "" {
		return nil, fmt.Errorf("empty SQL query for IoTDB table model (were queries generated with --sql-dialect table?)")
	}

	start := time.Now()
	var dataSet *v2client.SessionDataSet
	var err error

	if sessionPoolSize > 0 {
		session, getErr := tableSessionPool.GetSession()
		if getErr != nil {
			return nil, fmt.Errorf("table sessionPool GetSession error: %w", getErr)
		}
		defer session.Close()
		dataSet, err = session.ExecuteQueryStatement(sql, &timeoutInMs)
	} else {
		dataSet, err = p.session.ExecuteQueryStatement(sql, &timeoutInMs)
	}

	if err != nil {
		log.Printf("An error occurred while executing table query SQL: %s, err: %v\n", sql, err)
		return nil, err
	}
	if dataSet != nil {
		defer dataSet.Close()
		if p.printResponses {
			if err := printTableDataSet(sql, dataSet); err != nil {
				return nil, err
			}
		} else {
			for {
				next, nextErr := dataSet.Next()
				if nextErr != nil {
					log.Printf("An error occurred while iterating table query SQL: %s, err: %v\n", sql, nextErr)
					return nil, nextErr
				}
				if !next {
					break
				}
			}
		}
	}

	took := float64(time.Since(start).Nanoseconds()) / 1e6
	stat := query.GetStat()
	stat.Init(q.HumanLabelName(), took)
	return []*query.Stat{stat}, nil
}

func printTableDataSet(sql string, sds *v2client.SessionDataSet) error {
	fmt.Printf("\nResponse for query '%s':\n", sql)
	colNames := sds.GetColumnNames()
	for _, col := range colNames {
		fmt.Printf("%s\t", col)
	}
	fmt.Println()

	printedRowsCount := 0
	for {
		next, err := sds.Next()
		if err != nil {
			return err
		}
		if !next {
			break
		}
		for i := range colNames {
			colIdx := int32(i + 1) // 1-based in iotdb-client-go/v2
			isNull, err := sds.IsNullByIndex(colIdx)
			if err != nil {
				return err
			}
			if isNull {
				fmt.Print("null\t")
			} else {
				v, err := sds.GetStringByIndex(colIdx)
				if err != nil {
					return err
				}
				fmt.Printf("%s\t", v)
			}
		}
		fmt.Println()
		printedRowsCount++
	}
	if printedRowsCount == 0 {
		fmt.Println("Empty Set.")
	}
	return nil
}
