package domain

import (
	"strconv"
	"time"
)

const (
	daysInWeek  = 7
	weekKeyLen  = 8
	isoJanuary4 = 4
)

type Week struct {
	year  int
	month time.Month
	day   int
	zone  *time.Location
}

func WeekOf(t time.Time, zone *time.Location) Week {
	zone = zoneOrUTC(zone)
	local := t.In(zone)
	year, month, day := local.Date()
	behind := (int(local.Weekday()) + daysInWeek - 1) % daysInWeek
	monday := time.Date(year, month, day-behind, 12, 0, 0, 0, zone)
	year, month, day = monday.Date()
	return Week{year: year, month: month, day: day, zone: zone}
}

func ParseWeek(text string, zone *time.Location) (Week, error) {
	zone = zoneOrUTC(zone)
	if len(text) == weekKeyLen && text[4] == '-' && text[5] == 'W' {
		year, yearErr := strconv.Atoi(text[:4])
		number, numberErr := strconv.Atoi(text[6:])
		if yearErr != nil || numberErr != nil || number < 1 {
			return Week{}, invalid("week", "is not a week like 2026-W50 or a date like 2026-12-07")
		}
		january4 := WeekOf(time.Date(year, time.January, isoJanuary4, 12, 0, 0, 0, zone), zone)
		week := january4.Plus(number - 1)
		if isoYear, isoNumber := week.Monday().ISOWeek(); isoYear != year || isoNumber != number {
			return Week{}, invalid("week", "has no such number in that year")
		}
		return week, nil
	}
	day, err := time.ParseInLocation(time.DateOnly, text, zone)
	if err != nil {
		return Week{}, invalid("week", "is not a week like 2026-W50 or a date like 2026-12-07")
	}
	return WeekOf(day, zone), nil
}

func (w Week) Monday() time.Time { return time.Date(w.year, w.month, w.day, 12, 0, 0, 0, w.zone) }

func (w Week) Zone() *time.Location { return zoneOrUTC(w.zone) }

func (w Week) Plus(weeks int) Week {
	return WeekOf(time.Date(w.year, w.month, w.day+weeks*daysInWeek, 12, 0, 0, 0, w.Zone()), w.Zone())
}

func (w Week) Day(i int) time.Time {
	return time.Date(w.year, w.month, w.day+i, 0, 0, 0, 0, w.Zone())
}

func (w Week) Start() time.Time { return w.Day(0) }

func (w Week) End() time.Time { return w.Day(daysInWeek) }

func (w Week) Contains(t time.Time) bool { return !t.Before(w.Start()) && t.Before(w.End()) }

func (w Week) DayIndex(t time.Time) int {
	for i := daysInWeek - 1; i >= 0; i-- {
		if !t.Before(w.Day(i)) {
			return i
		}
	}
	return 0
}

func (w Week) Key() string {
	year, number := w.Monday().ISOWeek()
	return strconv.Itoa(year) + "-W" + pad2(number)
}

func (w Week) Started(now time.Time) bool { return !now.Before(w.Start()) }

func (w Week) Over(now time.Time) bool { return !now.Before(w.End()) }

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
