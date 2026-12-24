package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/store"
)

// teach keeps in the company's Knowledge what customers are told, and how requests were solved, so
// every agent and every search in the cell knows it.
func (s *Service) teach(ctx context.Context) error {
	if s.Cell.Knowledge == "" {
		return nil
	}
	type version struct {
		ID string `json:"id"`
		V  string `json:"v"`
	}
	l, err := store.All[version](ctx, s.DB, `SELECT 'topic/'||id AS id, changed_at AS v FROM topic WHERE gone=0 AND released=1 AND tell<>''
		UNION ALL SELECT * FROM (SELECT 'request/'||id AS id, last_at||done_at AS v FROM request WHERE state='done' AND answered_at<>'' ORDER BY done_at DESC LIMIT 3000)`)
	if err != nil {
		return err
	}
	all := map[string]string{}
	for _, x := range l {
		all[x.ID] = x.V
	}
	err = s.Cell.Teach(ctx, all, func(ctx context.Context, id string) (cell.Doc, error) {
		kind, n := split(id)
		if kind == "topic" {
			t, err := s.topic(ctx, n)
			return cell.Doc{Kind: "document", Title: t.Title, Body: strings.TrimSpace(t.Covers + "\n\n" + t.Tell + "\n\n" + t.How), URL: s.Config.URL + "/topics/" + itoa(n)}, err
		}
		r, err := s.request(ctx, n)
		if err != nil {
			return cell.Doc{}, err
		}
		ms, err := s.messages(ctx, n)
		var b strings.Builder
		for _, m := range ms {
			if m.State != "failed" {
				fmt.Fprintf(&b, "%s, %s:\n%s\n\n", m.ByName, m.At[:min(10, len(m.At))], m.Text)
			}
		}
		return cell.Doc{Kind: "ticket", Title: fmt.Sprintf("#%d %s", r.ID, r.Gist), Body: first2(b.String(), 60000), URL: s.Config.URL + "/requests/" + itoa(n), Author: r.Name}, err
	})
	if errors.Is(err, cell.ErrOff) {
		return nil
	}
	return err
}
