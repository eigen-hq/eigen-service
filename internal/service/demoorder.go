package service

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/store"
)

var (
	demoAgain    = regexp.MustCompile(`\b(jede[nrs]?|täglich|every|each)\b`)
	demoMonthDay = regexp.MustCompile(`\bam (\d{1,2})\. (?:jede[ns]|im) monat|\bon the (\d{1,2})(?:st|nd|rd|th)`)
	demoHour     = regexp.MustCompile(`\b(?:um|at) (\d{1,2})(?::(\d\d))?(?: ?uhr)?(?: ?(pm))?`)
	demoWeek     = [][2]string{{"montag", "monday"}, {"dienstag", "tuesday"}, {"mittwoch", "wednesday"}, {"donnerstag", "thursday"},
		{"freitag", "friday"}, {"samstag", "saturday"}, {"sonntag", "sunday"}}
)

// demoOrder takes a standing order out of a sentence such as "Sag mir jeden Montag um 8, wer wartet".
func demoOrder(ask string) map[string]any {
	ask = strings.TrimSpace(ask)
	low := strings.ToLower(ask)
	month := demoMonthDay.FindStringSubmatch(low)
	if month == nil && !demoAgain.MatchString(low) {
		return nil
	}
	in := map[string]any{"time": "08:00"}
	if m := demoHour.FindStringSubmatch(low); m != nil {
		h, _ := strconv.Atoi(m[1])
		if m[3] != "" && h < 12 {
			h += 12
		}
		in["time"] = strconv.Itoa(h) + ":" + cmp.Or(m[2], "00")
	}
	if month != nil {
		in["monthDay"], _ = strconv.Atoi(cmp.Or(month[1], month[2]))
	} else {
		on := []int{}
		for i, d := range demoWeek {
			if strings.Contains(low, d[0]) || strings.Contains(low, d[1]) {
				on = append(on, i+1)
			}
		}
		if len(on) == 0 && (strings.Contains(low, "woche") || strings.Contains(low, "week")) {
			on = []int{1}
		}
		in["days"] = on
	}
	// What follows the when is the order.
	task := ask
	if i := strings.IndexAny(ask, ",:"); i > 0 && i < len(ask)-3 {
		task = strings.TrimSpace(ask[i+1:])
	}
	r := []rune(strings.TrimRight(task, "?."))
	in["task"], in["title"] = task, first(strings.ToUpper(string(r[:1]))+string(r[1:]), 44)
	return in
}

// demoOrdered says when a new standing order comes for the first time.
func demoOrdered(answer string) (string, bool) {
	var o struct{ When, Next string }
	if json.Unmarshal([]byte(answer), &o) != nil || o.When == "" || o.Next == "" {
		return "", false
	}
	return "Mache ich, " + o.When + ". Zum ersten Mal liegt es am " + store.Parse(o.Next).Local().Format("2.1.") + " auf Heute.", true
}
