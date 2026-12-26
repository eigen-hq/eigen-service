package service

import (
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Facts change while people talk: from January a check-up costs 75 €. Whoever says that to their assistant
// confirms it there, with a yes to the very sentences that are new (S-92). The yes says that they are right.
// Whether the agent answers alone with them is another question.

// weave makes one new sentence the whole text a topic has with it.
func weave(t Topic, in TopicChange) (TopicChange, error) {
	add, goes := strings.TrimSpace(in.Add), strings.TrimSpace(in.Replace)
	if add == "" && goes == "" {
		return in, nil
	}
	if in.Tell != nil {
		return in, fault.Bad("Der ganze Text oder nur ein Satz? | Beides zusammen passt nicht. | Nimm tell für alles, oder add für das, was neu ist.",
			"The whole text, or only a sentence? | Both together do not fit. | Take tell for all of it, or add for what is new.")
	}
	tell := t.Tell
	switch n := strings.Count(tell, goes); {
	case goes == "":
		sep := " "
		if strings.Contains(tell, "\n") {
			sep = "\n"
		}
		tell = strings.TrimSpace(strings.TrimSpace(tell) + sep + add)
	case n == 1:
		tell = strings.TrimSpace(strings.ReplaceAll(strings.Replace(tell, goes, add, 1), "  ", " "))
	default:
		return in, fault.New(409, "not-there", "Diese Worte stehen so nicht genau einmal im Thema „"+t.Title+"“. | Dort steht: "+first(t.Tell, 1200)+" | Gib in replace genau das an, was gehen soll.",
			"These words do not stand exactly once in the topic “"+t.Title+"”. | It says: "+first(t.Tell, 1200)+" | Give in replace exactly what is to go.").Then("changeTopic")
	}
	in.Add, in.Replace, in.Tell = "", "", &tell
	return in, nil
}

// woven is weave for what an AI hands in, so a card shows the text there will be.
func (s *Service) woven(ctx context.Context, in TopicChange) TopicChange {
	in = s.titled(ctx, in)
	t, err := s.changing(ctx, in)
	if err != nil {
		return in
	}
	out, err := weave(t, in)
	if err != nil {
		return in // the operation says why
	}
	return out
}

// titled finds the topic an AI names only by its title, so that there are never two of one name. What it wrote for a
// new one comes into the one there is, and nothing in there goes for it.
func (s *Service) titled(ctx context.Context, in TopicChange) TopicChange {
	if in.Topic != 0 || in.Title == nil {
		return in
	}
	ids, err := store.All[called](ctx, s.DB, `SELECT id, title AS name, '' AS email, '' AS about FROM topic WHERE gone=0`)
	if err != nil {
		return in
	}
	is := table.Fold(strings.TrimSpace(*in.Title))
	i := slices.IndexFunc(ids, func(c called) bool { return table.Fold(c.Name) == is })
	if i < 0 {
		return in
	}
	in.Topic, in.Title = ids[i].ID, nil
	if in.Tell != nil && in.Add == "" && in.Replace == "" {
		in.Add, in.Tell = *in.Tell, nil
	}
	return in
}

// changing is the topic a change is about; a new one is empty.
func (s *Service) changing(ctx context.Context, in TopicChange) (Topic, error) {
	if in.Topic != 0 {
		return s.topic(ctx, in.Topic)
	}
	t := Topic{}
	if in.Title != nil {
		t.Title = strings.TrimSpace(*in.Title)
	}
	return t, nil
}

// confirms: an AI says that a person confirms this. That is theirs to say, wherever the text may reach a customer
// before anyone here has read it.
func (s *Service) confirms(ctx context.Context, in TopicChange) bool {
	if in.Released == nil || !*in.Released {
		return false
	}
	if via := who.From(ctx).Via; via == who.Assistant || via == who.Auto {
		return true
	}
	for _, id := range append([]int64{in.Topic}, in.Also...) {
		if t, err := s.topic(ctx, id); err == nil && (t.Alone || t.Shown) {
			return true
		}
	}
	return false
}

// confirmable says why there is nothing to say yes to.
func (s *Service) confirmable(ctx context.Context, in TopicChange) error {
	t, err := s.changing(ctx, in)
	if err != nil {
		return err
	}
	if t.Title == "" {
		return noTitle()
	}
	if in, err = weave(t, in); err != nil {
		return err
	}
	if in.Tell == nil && strings.TrimSpace(t.Tell) == "" || in.Tell != nil && strings.TrimSpace(*in.Tell) == "" {
		return nothingToTell()
	}
	return nil
}

// turned is what a topic tells before and after a change.
func (s *Service) turned(ctx context.Context, in TopicChange) (t Topic, tell string, fresh, gone []string) {
	t, err := s.changing(ctx, in)
	if err != nil {
		return t, "", nil, nil
	}
	if in, err = weave(t, in); err != nil {
		return t, "", nil, nil
	}
	tell = t.Tell
	if in.Tell != nil {
		tell = strings.TrimSpace(*in.Tell)
	}
	return t, tell, without(tell, t.Tell), without(t.Tell, tell)
}

// without are the sentences of a text another one does not have.
func without(text, other string) (out []string) {
	has := sentences(other)
	for _, x := range sentences(text) {
		if !slices.Contains(has, x) {
			out = append(out, x)
		}
	}
	return out
}

const inTitle = 220 // so much of what someone says yes to stands in the title; more stands below it

func (s *Service) confirming(ctx context.Context, in TopicChange) (string, string) {
	t, _, fresh, _ := s.turned(ctx, in)
	if t.Title == "" {
		return "", ""
	}
	ask := words.T{De: "Stimmt, was in „" + t.Title + "“ steht?", En: "Is what “" + t.Title + "” says right?"}
	if len(fresh) > 0 {
		what := first(strings.Join(fresh, " "), inTitle)
		ask = words.T{De: "Stimmt das zu „" + t.Title + "“? " + what, En: "Is this right for “" + t.Title + "”? " + what}
	}
	at := ""
	if t.ID != 0 {
		at = topicRef(t.ID)
	}
	return ask.Both(), at
}

// confirmed is what someone has to read before that yes, as far as the title does not say it.
func (s *Service) confirmed(ctx context.Context, in TopicChange) string {
	t, tell, fresh, gone := s.turned(ctx, in)
	lang := who.From(ctx).Lang
	var out []string
	if all := strings.Join(fresh, " "); len(fresh) == 0 {
		out = append(out, tell)
	} else if first(all, inTitle) != all {
		out = append(out, all)
	}
	if len(gone) > 0 {
		out = append(out, words.T{De: "Das fällt weg: ", En: "This goes: "}.In(lang)+strings.Join(gone, " "))
	}
	for _, id := range in.Also { // the same price elsewhere, sentence for sentence
		o, err := s.topic(ctx, id)
		if err != nil {
			continue
		}
		if says := without(proof.All(proof.Swapped(t.Tell, tell), o.Tell), o.Tell); len(says) > 0 {
			out = append(out, words.T{De: "Auch in „" + o.Title + "“: ", En: "In “" + o.Title + "”, too: "}.In(lang)+strings.Join(says, " "))
		}
	}
	if in.How != nil && strings.TrimSpace(*in.How) != t.How {
		out = append(out, words.T{De: "Nur für euch: ", En: "Only for you here: "}.In(lang)+strings.TrimSpace(*in.How))
	}
	return strings.Join(out, "\n\n")
}

// lost are the sentences a change took out of a text whose facts stand nowhere in it any more: half an input
// must not empty a topic without a word.
func lost(was, now string) (out []string) {
	for _, x := range without(was, now) {
		if slices.ContainsFunc(proof.Check(x, []proof.Source{{Ref: "now", Text: now}}), func(f proof.Fact) bool { return f.State == proof.Open }) {
			out = append(out, x)
		}
	}
	return out
}
