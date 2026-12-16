package domain

import "time"

const (
	stampLayout = "2006-01-02 15:04 -07:00"
	clockLayout = "15:04 -07:00"
)

func zoneOrUTC(zone *time.Location) *time.Location {
	if zone == nil {
		return time.UTC
	}
	return zone
}

func LocalStamp(t time.Time, zone *time.Location) string {
	return t.In(zoneOrUTC(zone)).Format(stampLayout)
}

func LocalClock(t time.Time, zone *time.Location) string {
	return t.In(zoneOrUTC(zone)).Format(clockLayout)
}

func LocalDate(t time.Time, zone *time.Location) string {
	return t.In(zoneOrUTC(zone)).Format(time.DateOnly)
}
