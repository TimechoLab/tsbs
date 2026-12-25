package iotdb

import (
	"fmt"
	"strings"
	"time"

	"github.com/timescale/tsbs/cmd/tsbs_generate_queries/uses/iot"
	"github.com/timescale/tsbs/pkg/query"
)

// IoT produces IoTDB table-model SQL queries for all 13 IoT query types,
// aligned with TimescaleDB's query semantics.
type IoT struct {
	*iot.Core
	*BaseGenerator
}

func (i *IoT) getTrucksWhereWithNames(names []string) string {
	nameClauses := make([]string, len(names))
	for idx, s := range names {
		nameClauses[idx] = fmt.Sprintf("'%s'", s)
	}
	return fmt.Sprintf("name IN (%s)", strings.Join(nameClauses, ","))
}

func (i *IoT) getTruckWhereString(nTrucks int) string {
	names, err := i.GetRandomTrucks(nTrucks)
	panicIfErr(err)
	return i.getTrucksWhereWithNames(names)
}

// LastLocByTruck finds the last truck location for nTrucks.
func (i *IoT) LastLocByTruck(qi query.Query, nTrucks int) {
	sql := fmt.Sprintf(
		"SELECT name, driver, last_by(longitude, time) AS longitude, last_by(latitude, time) AS latitude FROM readings WHERE %s GROUP BY name, driver",
		i.getTruckWhereString(nTrucks),
	)

	humanLabel := "IoTDB last location by specific truck"
	humanDesc := fmt.Sprintf("%s: random %4d trucks", humanLabel, nTrucks)
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// LastLocPerTruck finds all the truck locations along with truck and driver names for a random fleet.
func (i *IoT) LastLocPerTruck(qi query.Query) {
	sql := fmt.Sprintf(
		"SELECT name, driver, last_by(longitude, time) AS longitude, last_by(latitude, time) AS latitude FROM readings WHERE name IS NOT NULL AND fleet = '%s' GROUP BY name, driver",
		i.GetRandomFleet(),
	)

	humanLabel := "IoTDB last location per truck"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// TrucksWithLowFuel finds all trucks whose latest fuel reading is under 10%.
func (i *IoT) TrucksWithLowFuel(qi query.Query) {
	sql := fmt.Sprintf(
		"SELECT name, driver, fuel_state FROM (SELECT name, driver, last_by(fuel_state, time) AS fuel_state FROM diagnostics WHERE name IS NOT NULL AND fleet = '%s' GROUP BY name, driver) WHERE fuel_state < 0.1",
		i.GetRandomFleet(),
	)

	humanLabel := "IoTDB trucks with low fuel"
	humanDesc := fmt.Sprintf("%s: under 10 percent", humanLabel)
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// TrucksWithHighLoad finds all trucks whose latest load exceeds 90% of load_capacity.
func (i *IoT) TrucksWithHighLoad(qi query.Query) {
	sql := fmt.Sprintf(
		"SELECT name, driver, current_load FROM (SELECT name, driver, load_capacity, last_by(current_load, time) AS current_load FROM diagnostics WHERE name IS NOT NULL AND fleet = '%s' GROUP BY name, driver, load_capacity) WHERE current_load / CAST(load_capacity AS DOUBLE) > 0.9",
		i.GetRandomFleet(),
	)

	humanLabel := "IoTDB trucks with high load"
	humanDesc := fmt.Sprintf("%s: over 90 percent", humanLabel)
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// StationaryTrucks finds all trucks that have low average velocity in a 10-minute time window.
func (i *IoT) StationaryTrucks(qi query.Query) {
	interval := i.Interval.MustRandWindow(iot.StationaryDuration)
	sql := fmt.Sprintf(
		"SELECT name, driver FROM readings WHERE time >= %s AND time < %s AND name IS NOT NULL AND fleet = '%s' GROUP BY name, driver HAVING avg(velocity) < 1",
		i.formatTableBound(interval.Start()),
		i.formatTableBound(interval.End()),
		i.GetRandomFleet(),
	)

	humanLabel := "IoTDB stationary trucks"
	humanDesc := fmt.Sprintf("%s: with low avg velocity in last 10 minutes", humanLabel)
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// TrucksWithLongDrivingSessions finds all trucks that have not stopped at least 20 mins in a 4-hour window.
func (i *IoT) TrucksWithLongDrivingSessions(qi query.Query) {
	interval := i.Interval.MustRandWindow(iot.LongDrivingSessionDuration)
	sql := fmt.Sprintf(
		"SELECT name, driver FROM (SELECT DATE_BIN(10m, time) AS ten_minutes, name, driver FROM readings WHERE time >= %s AND time < %s AND name IS NOT NULL AND fleet = '%s' GROUP BY 1, name, driver HAVING avg(velocity) > 1) GROUP BY name, driver HAVING count(ten_minutes) > %d",
		i.formatTableBound(interval.Start()),
		i.formatTableBound(interval.End()),
		i.GetRandomFleet(),
		tenMinutePeriods(5, iot.LongDrivingSessionDuration),
	)

	humanLabel := "IoTDB trucks with longer driving sessions"
	humanDesc := fmt.Sprintf("%s: stopped less than 20 mins in 4 hour period", humanLabel)
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// TrucksWithLongDailySessions finds all trucks that have driven more than 10 hours in a 24-hour window.
func (i *IoT) TrucksWithLongDailySessions(qi query.Query) {
	interval := i.Interval.MustRandWindow(iot.DailyDrivingDuration)
	sql := fmt.Sprintf(
		"SELECT name, driver FROM (SELECT DATE_BIN(10m, time) AS ten_minutes, name, driver FROM readings WHERE time >= %s AND time < %s AND name IS NOT NULL AND fleet = '%s' GROUP BY 1, name, driver HAVING avg(velocity) > 1) GROUP BY name, driver HAVING count(ten_minutes) > %d",
		i.formatTableBound(interval.Start()),
		i.formatTableBound(interval.End()),
		i.GetRandomFleet(),
		tenMinutePeriods(35, iot.DailyDrivingDuration),
	)

	humanLabel := "IoTDB trucks with longer daily sessions"
	humanDesc := fmt.Sprintf("%s: drove more than 10 hours in the last 24 hours", humanLabel)
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// AvgVsProjectedFuelConsumption calculates average and projected fuel consumption per fleet.
func (i *IoT) AvgVsProjectedFuelConsumption(qi query.Query) {
	sql := "SELECT fleet, avg(fuel_consumption) AS avg_fuel_consumption, avg(CAST(nominal_fuel_consumption AS DOUBLE)) AS projected_fuel_consumption FROM readings WHERE velocity > 1 AND fleet IS NOT NULL AND nominal_fuel_consumption IS NOT NULL AND name IS NOT NULL GROUP BY fleet"

	humanLabel := "IoTDB average vs projected fuel consumption per fleet"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// AvgDailyDrivingDuration finds the average driving duration per driver per day.
func (i *IoT) AvgDailyDrivingDuration(qi query.Query) {
	sql := `WITH ten_minute_driving_sessions AS (
SELECT DATE_BIN(10m, time) AS ten_minutes, fleet, name, driver
FROM readings
WHERE name IS NOT NULL
GROUP BY 1, fleet, name, driver
HAVING avg(velocity) > 1
), daily_total_session AS (
SELECT DATE_BIN(24h, ten_minutes) AS day, fleet, name, driver, count(*) / 6 AS hours
FROM ten_minute_driving_sessions
GROUP BY 1, fleet, name, driver
)
SELECT fleet, name, driver, avg(hours) AS avg_daily_hours
FROM daily_total_session
GROUP BY fleet, name, driver`

	humanLabel := "IoTDB average driver driving duration per day"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// AvgDailyDrivingSession finds the average driving session without stopping per driver per day.
// CAST(timestamp AS INT64) returns server ticks. Report the mean duration in milliseconds.
func (i *IoT) AvgDailyDrivingSession(qi query.Query) {
	duration := "avg(CAST(stop_time AS INT64) - CAST(start_time AS INT64))"
	if ticksPerMs := time.Millisecond / i.TimestampPrecision.Duration(); ticksPerMs > 1 {
		duration += fmt.Sprintf(" / %d.0", ticksPerMs)
	}
	orderBy := ""
	if i.SameWithTimescaleDB {
		orderBy = "\nORDER BY name, 2"
	}
	sql := fmt.Sprintf(`WITH driver_status AS (
SELECT name, DATE_BIN(10m, time) AS ten_minutes, avg(velocity) > 5 AS driving
FROM readings
WHERE name IS NOT NULL
GROUP BY name, 2
), driver_status_change AS (
SELECT name, ten_minutes AS start_time, lead(ten_minutes) OVER (PARTITION BY name ORDER BY ten_minutes) AS stop_time, driving
FROM (
SELECT name, ten_minutes, driving, lag(driving) OVER (PARTITION BY name ORDER BY ten_minutes) AS prev_driving
FROM driver_status
) x
WHERE x.driving <> x.prev_driving
)
SELECT name, DATE_BIN(24h, start_time) AS day, %s AS duration
FROM driver_status_change
WHERE driving = true
GROUP BY name, 2%s`, duration, orderBy)

	humanLabel := "IoTDB average driver driving session without stopping per day"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// AvgLoad finds the average load percentage per truck model per fleet.
func (i *IoT) AvgLoad(qi query.Query) {
	sql := `SELECT fleet, model, load_capacity, avg(avg_load / CAST(load_capacity AS DOUBLE)) AS avg_load_percentage
FROM (
SELECT name, fleet, model, load_capacity, avg(current_load) AS avg_load
FROM diagnostics
WHERE name IS NOT NULL
GROUP BY name, fleet, model, load_capacity
)
GROUP BY fleet, model, load_capacity`

	humanLabel := "IoTDB average load per truck model per fleet"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// DailyTruckActivity returns the fraction of a day trucks have been active per day per fleet per model.
func (i *IoT) DailyTruckActivity(qi query.Query) {
	orderBy := ""
	if i.SameWithTimescaleDB {
		orderBy = "\nORDER BY day"
	}
	sql := fmt.Sprintf(`SELECT fleet, model, DATE_BIN(24h, ten_minutes) AS day, sum(ten_mins_per_day) / 144 AS daily_activity
FROM (
SELECT DATE_BIN(10m, time) AS ten_minutes, name, fleet, model, count(*) AS ten_mins_per_day
FROM diagnostics
WHERE name IS NOT NULL
GROUP BY 1, name, fleet, model
HAVING avg(status) < 1
)
GROUP BY 1, 2, 3%s`, orderBy)

	humanLabel := "IoTDB daily truck activity per fleet per model"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// TruckBreakdownFrequency calculates the number of times a truck model broke down.
func (i *IoT) TruckBreakdownFrequency(qi query.Query) {
	sql := `WITH breakdown_per_truck_per_ten_minutes AS (
SELECT DATE_BIN(10m, time) AS ten_minutes, name, model, CAST(count_if(status = 0) AS DOUBLE) / count(*) >= 0.5 AS broken_down
FROM diagnostics
WHERE name IS NOT NULL
GROUP BY 1, name, model
), breakdowns_per_truck AS (
SELECT ten_minutes, name, model, broken_down, lead(broken_down) OVER (PARTITION BY name ORDER BY ten_minutes) AS next_broken_down
FROM breakdown_per_truck_per_ten_minutes
)
SELECT model, count(*)
FROM breakdowns_per_truck
WHERE broken_down = false AND next_broken_down = true
GROUP BY model`

	humanLabel := "IoTDB truck breakdown frequency per model"
	humanDesc := humanLabel
	i.fillInQuery(qi, humanLabel, humanDesc, sql)
}

// tenMinutePeriods calculates the number of 10-minute periods that fit in
// the time duration after subtracting minutesPerHour rest minutes per hour.
func tenMinutePeriods(minutesPerHour float64, duration time.Duration) int {
	durationMinutes := duration.Minutes()
	leftover := minutesPerHour * duration.Hours()
	return int((durationMinutes - leftover) / 10)
}
