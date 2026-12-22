package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// unit is a unit of time a member may write a reminder's time in.
type unit struct {
	length  time.Duration
	name    string   // in words, singular
	short   string   // how a suggestion's value writes it
	aliases []string // every way a member may write it
}

const (
	day  = 24 * time.Hour
	week = 7 * day
)

// units are the units, smallest first.
var units = []unit{
	{time.Minute, "minute", "m", []string{"m", "min", "mins", "minute", "minutes"}},
	{time.Hour, "hour", "h", []string{"h", "hr", "hrs", "hour", "hours"}},
	{day, "day", "d", []string{"d", "day", "days"}},
	{week, "week", "w", []string{"w", "wk", "wks", "week", "weeks"}},
}

// unitNamed is the unit a member wrote as name.
func unitNamed(name string) (unit, bool) {
	for _, u := range units {
		for _, a := range u.aliases {
			if a == name {
				return u, true
			}
		}
	}
	return unit{}, false
}

// parseAhead reads how far ahead a member asked to be reminded:
// "tomorrow", or numbers each followed by a unit, optionally after "in",
// such as "in 3 hours", "90 min", "1h30m" or "2 days 4 hours". A time
// past a year comes back as more than maxAhead.
func parseAhead(when string) (time.Duration, bool) {
	s := strings.ToLower(strings.TrimSpace(when))
	if s == "tomorrow" {
		return day, true
	}
	if rest, ok := strings.CutPrefix(s, "in "); ok {
		s = strings.TrimSpace(rest)
	}
	var total time.Duration
	parts := 0
	for s != "" {
		digits := len(s) - len(strings.TrimLeft(s, "0123456789"))
		if digits == 0 {
			return 0, false
		}
		n, err := strconv.Atoi(s[:digits])
		s = strings.TrimLeft(s[digits:], " ")
		letters := len(s) - len(strings.TrimLeft(s, "abcdefghijklmnopqrstuvwxyz"))
		u, ok := unitNamed(s[:letters])
		if !ok {
			return 0, false
		}
		s = strings.TrimLeft(s[letters:], " ")
		if err != nil || time.Duration(n) > maxAhead/u.length {
			total = maxAhead + time.Minute // past a year, however far
		} else if total <= maxAhead {
			total += time.Duration(n) * u.length
		}
		parts++
	}
	return total, parts > 0
}

// describe is d in words, such as "in 2 hours 15 minutes", or "tomorrow"
// for a day. Weeks are used only for a whole number of them.
func describe(d time.Duration) string {
	if d == day {
		return "tomorrow"
	}
	var words []string
	for _, p := range split(d) {
		words = append(words, count(p.n, p.unit.name))
	}
	return "in " + strings.Join(words, " ")
}

// compact is d as a value parseAhead reads, such as "2h15m".
func compact(d time.Duration) string {
	var s string
	for _, p := range split(d) {
		s += strconv.FormatInt(p.n, 10) + p.unit.short
	}
	return s
}

type part struct {
	n    int64
	unit unit
}

// split is d as whole units, largest first, with weeks only when the days
// are a whole number of them.
func split(d time.Duration) []part {
	var out []part
	if d >= week && d%week == 0 {
		return []part{{int64(d / week), units[3]}}
	}
	for i := 2; i >= 0; i-- {
		u := units[i]
		if n := d / u.length; n > 0 {
			out = append(out, part{int64(n), u})
			d -= n * u.length
		}
	}
	return out
}

// count is "1 hour" or "n hours".
func count(n int64, name string) string {
	if n == 1 {
		return "1 " + name
	}
	return strconv.FormatInt(n, 10) + " " + name + "s"
}

// common are the times suggested before the member types anything.
var common = []time.Duration{10 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, day, week}

// suggestTimes suggests times for when as the member types it: common
// times at first; for a bare number, that many of each unit within a
// year; for a time it can read, that time in words; and otherwise the
// common times whose words hold what's typed.
func suggestTimes(a *puffsy.Autocomplete) ([]puffsy.Choice, error) {
	typed := strings.ToLower(strings.TrimSpace(a.Typed))
	if n, err := strconv.ParseInt(typed, 10, 64); err == nil {
		var out []puffsy.Choice
		for _, u := range units {
			if n > 0 && time.Duration(n) <= maxAhead/u.length {
				out = append(out, choice("in "+count(n, u.name), strconv.FormatInt(n, 10)+u.short))
			}
		}
		return out, nil
	}
	if d, ok := parseAhead(typed); ok && d > 0 && d <= maxAhead {
		return []puffsy.Choice{choice(describe(d), compact(d))}, nil
	}
	out := []puffsy.Choice{}
	for _, d := range common {
		if strings.Contains(describe(d), typed) {
			out = append(out, choice(describe(d), compact(d)))
		}
	}
	return out, nil
}

func choice(name, value string) puffsy.Choice {
	return puffsy.Choice{Name: name, String: value}
}
