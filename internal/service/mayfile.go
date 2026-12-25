package service

import (
	"context"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Everyone here sees every request, and so its files. A file somebody only gave the agent in a talk is
// theirs, until they send it along or put it with a topic.

// mayFile says whether the person in ctx may open a file.
func (s *Service) mayFile(ctx context.Context, f files.File) error {
	me := who.From(ctx)
	switch {
	case me.Sub != "" && me.Sub == f.By:
		return nil
	case me.Sub == "" && (me.Via == who.Rule || me.Via == who.Auto || me.Via == who.Chat): // the app at its own work
		return nil
	}
	n, err := store.One[int](ctx, s.DB, `SELECT EXISTS (SELECT 1 FROM message m, json_each(m.files) WHERE m.files<>'[]' AND value=?1)
		OR EXISTS (SELECT 1 FROM topic t, json_each(t.files) WHERE t.files<>'[]' AND value=?1)
		OR EXISTS (SELECT 1 FROM x_source WHERE file=?1) OR EXISTS (SELECT 1 FROM lesson WHERE file=?1) OR EXISTS (SELECT 1 FROM house WHERE logo=?1) OR EXISTS (SELECT 1 FROM x_upload WHERE file=?1)
		OR EXISTS (SELECT 1 FROM proposal p WHERE p.kind<>'report' AND json_valid(p.input) AND (json_extract(p.input,'$.file')=?1 OR EXISTS (SELECT 1 FROM json_each(p.input,'$.files') WHERE value=?1)))`, f.ID)
	if err == nil && n == 0 {
		err = fault.Missing("Diese Datei", "This file")
	}
	return err
}

// carries refuses to send along or to put anywhere what whoever asks for it may not open.
func carries[I any](s *Service, of func(in I) []int64) op.Option[I] {
	return op.May(func(ctx context.Context, in I) error {
		for _, id := range of(in) {
			if _, err := s.File(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// some is a file's number, if there is one.
func some(id int64) []int64 {
	if id == 0 {
		return nil
	}
	return []int64{id}
}
