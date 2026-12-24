package service

import (
	"context"

	"github.com/eigen-hq/eigen-kit/who"
)

var demoPeople = []who.Person{{Sub: "jana", Name: "Jana Lindner", Username: "jana", Email: "jana@radwerk.example", Admin: true}, {Sub: "tom", Name: "Tom Brandt", Username: "tom", Email: "tom@radwerk.example"}}

func (s *Service) demo(ctx context.Context) error { return nil }

func demoThink(q thought) (string, any, string) { return "", nil, "?" }
