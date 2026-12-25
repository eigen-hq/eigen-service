package service

import (
	"regexp"
	"strings"
	"time"
)

// What the example's page shows, in English: the model of the example says it from here.
var demoEnglish = map[string]Tongue{
	"Versand":        {"Shipping", "Shipping costs €4.90 and is free within Germany for orders of €80 or more. Parcels arrive within 2 to 4 working days, bikes within 5 to 8 working days by freight. We deliver to Germany and Austria; to Austria shipping is always €9.90. The link in the shipping mail shows where a parcel is."},
	"Öffnungszeiten": {"Opening hours", "The shop at Kanalstraße 12 in Leipzig is open Tuesday to Friday from 10:00 to 18:30 and Saturday from 10:00 to 15:00. We are closed on Sunday and Monday. You can park in the yard behind the building."},
	"Werkstatt":      {"Workshop", "A full check costs €69, or €89 for an e-bike. Appointments are usually available within 10 days, to be booked at radwerk.example/werkstatt or by phone on 030 23125 014. The bike can be dropped off the evening before. We do repairs under €50 without asking; above that we call first."},
	"Rückgabe":       {"Returns", "You have 30 days to return anything you have not ridden. We send the return label by mail, and returning is free. The money is back within 14 days after the return arrives."},
	"Ersatzteile":    {"Spare parts", "We find the right part by the frame number. It is under the bottom bracket. Our city bikes (the number begins with WR-2) take pads for rim brakes. Brake pads cost €14.90 a pair, an inner tube €7.90, a chain from €24.90. What is not in stock we order within 3 to 5 working days."},
}

var demoNotice = regexp.MustCompile(`^Am \pL+, den (\d+)\. (\pL+) schließt die Werkstatt`)

func demoTongue(text string) Tongue {
	title, rest, _ := strings.Cut(strings.TrimPrefix(text, "Title: "), "\n\n")
	if m := demoNotice.FindStringSubmatch(rest); m != nil {
		for at := now(); at.Before(now().AddDate(0, 0, 14)); at = at.AddDate(0, 0, 1) {
			if strings.Contains(rest, demoDay(at)) {
				return Tongue{Translation: "On " + at.Format("Monday, 2 January") + " the workshop closes at 14:00 already, we are taking stock. The shop stays open."}
			}
		}
	}
	if l := demoFeasts(now()); len(l) > 0 && l.shut().De == rest {
		return Tongue{Translation: l.shut().En}
	}
	for _, t := range demoTopics {
		if t.title == title && t.tell == rest {
			return demoEnglish[title]
		}
	}
	return Tongue{}
}

// demoOpen moves an answer a person gave to when the example's shop is open.
func demoOpen(t time.Time, zone *time.Location) time.Time {
	l := t.In(zone)
	for demoShut(l) || l.Hour() >= 18 {
		l = time.Date(l.Year(), l.Month(), l.Day()+1, 10, l.Minute(), 0, 0, zone)
	}
	if l.Hour() < 10 {
		l = time.Date(l.Year(), l.Month(), l.Day(), 10, l.Minute(), 0, 0, zone)
	}
	return l
}
