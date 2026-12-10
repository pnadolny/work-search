// Package week buckets civil dates into Sunday–Saturday weeks in America/Chicago.
package week

import (
	"fmt"
	"time"
)

// Chicago is the civil-date location for the log.
var Chicago = mustChicago()

func mustChicago() *time.Location {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		panic(err)
	}
	return loc
}

// CivilDate is the YYYY-MM-DD calendar date of t in America/Chicago.
func CivilDate(t time.Time) string {
	return t.In(Chicago).Format("2006-01-02")
}

// Parse accepts a real civil date in YYYY-MM-DD. It does not roll invalid days forward.
func Parse(s string) (time.Time, error) {
	if len(s) != 10 {
		return time.Time{}, fmt.Errorf("invalid date")
	}
	t, err := time.ParseInLocation("2006-01-02", s, Chicago)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date")
	}
	if t.Format("2006-01-02") != s {
		return time.Time{}, fmt.Errorf("invalid date")
	}
	return t, nil
}

// Bounds returns the Sunday and Saturday that contain date, as YYYY-MM-DD.
func Bounds(date string) (sunday, saturday string, err error) {
	t, err := Parse(date)
	if err != nil {
		return "", "", err
	}
	// time.Sunday is 0, so this walks back to the week's Sunday.
	sundayTime := t.AddDate(0, 0, -int(t.Weekday()))
	saturdayTime := sundayTime.AddDate(0, 0, 6)
	return sundayTime.Format("2006-01-02"), saturdayTime.Format("2006-01-02"), nil
}
