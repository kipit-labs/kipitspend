package domain

import "time"

// Clock tells the time: everything timed reads it, so tests run on a fake one.
type Clock interface {
	Now() time.Time
}

// SystemClock is the real time, in UTC.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

// Today is the date now in zone, UTC for "" or a zone the system doesn't know.
func Today(c Clock, zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return c.Now().In(loc).Format(time.DateOnly)
}
