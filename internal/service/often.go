package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// The same question again and again is work nobody needs: whoever finds the answer where they ask does not write.
// People do not go looking for what they could put there, so it is laid before them once it is worth it (S-109).

const (
	oftenIs   = 4  // so many people make a question a frequent one
	oftenDays = 30 // within this time
)

// oftenAsked asks for the topic most people were answered on by hand whether its text may stand on the page where they ask:
// one question a day at most, and none again about a topic they said no to or took off the page.
func (s *Service) oftenAsked(ctx context.Context) error {
	h, err := s.house(ctx)
	if err != nil || !h.Page {
		return err
	}
	type row struct {
		Topic int64 `json:"topic"`
		N     int   `json:"n"`
	}
	l, err := store.All[row](ctx, s.DB, `SELECT t.id AS topic, count(DISTINCT r.customer) AS n FROM topic t JOIN request r ON r.topic=t.id
		WHERE t.gone=0 AND t.shown=0 AND t.alone=0 AND trim(t.tell)<>'' AND r.state<>'aside' AND r.channel<>'us' AND r.at>=?1
		AND EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND m.dir='out' AND m.author='person')
		AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='topic/'||t.id AND (p.state IN ('open','later') OR p.kind='often' AND p.at>=?2))
		AND NOT EXISTS (SELECT 1 FROM kit_act a JOIN kit_change c ON c.act=a.id WHERE a.op='hideTopic' AND c.tbl='topic' AND c.rid=t.id)
		AND NOT EXISTS (SELECT 1 FROM proposal WHERE kind='often' AND at>=?3)
		GROUP BY t.id HAVING n>=?4 ORDER BY n DESC, t.id LIMIT 1`,
		store.Time(now().AddDate(0, 0, -oftenDays)), store.Time(now().AddDate(0, 0, -90)), store.Time(now().AddDate(0, 0, -1)), oftenIs)
	if err != nil || len(l) == 0 {
		return err
	}
	t, err := s.topic(ctx, l[0].Topic)
	if err != nil {
		return nil
	}
	raw, _ := json.Marshal(topicIn{Topic: t.ID})
	return s.act(ctx, "noticeOften", words.T{De: "Häufige Frage bemerkt", En: "Noticed a frequent question"}, func(ctx context.Context) error {
		store.Note(ctx, topicRef(t.ID), t.Title)
		_, err := s.Desk.Propose(ctx, desk.Proposal{Op: "showTopic", Input: raw, Kind: "often", Ref: topicRef(t.ID), Rank: 15,
			Title:   words.T{De: fmt.Sprintf("%d Leute haben in %d Tagen nach „%s“ gefragt. Soll die Antwort auf eurer Seite stehen?", l[0].N, oftenDays, t.Title), En: fmt.Sprintf("%d people asked about “%s” in %d days. Shall the answer stand on your page?", l[0].N, t.Title, oftenDays)}.Both(),
			Why:     words.T{De: "Dann finden Kunden sie, bevor sie schreiben, und ihr müsst sie nicht mehr beantworten.", En: "Then customers find it before they write, and you no longer have to answer it."}.Both(),
			Without: words.T{De: "Ihr beantwortet die Frage weiter einzeln.", En: "You go on answering the question one by one."}.Both()})
		return err
	})
}
