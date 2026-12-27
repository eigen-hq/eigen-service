// Package service is the app: requests come in, the agent reads and answers them, people decide
// what it may do and look at what it is unsure of. docs/concept.md says why it is built this way.
package service

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Title is the product's name for people. It stands nowhere else.
const Title = "Eigen Service"

// Service is the app at work.
type Service struct{ *app.Kit }

// App puts the product together. ui is the built page.
func App(ui fs.FS, version string) app.App {
	var s *Service
	var once sync.Once
	return app.App{
		Name: "service", Title: Title, Version: version, Migrations: migrations, UI: ui, WorksWith: []string{"crm", "erp"},
		Setup: func(k *app.Kit) error {
			s = &Service{k}
			return s.setup()
		},
		Answers: func(ctx context.Context, _ *app.Kit) mail.Who { return s.answers(ctx) },
		Shortcuts: []app.Shortcut{
			{Name: words.T{De: "Einen Anruf notieren", En: "Note a call"}, URL: "/?say"},
			{Name: words.T{De: "Anfragen", En: "Requests"}, URL: "/requests"},
		},
		Prompt: func(ctx context.Context, _ *app.Kit) string { return s.prompt(ctx) },
		Guide: `- What waits for a yes: getToday. Say each with its reason and what a yes does.
- A customer's request: findRequests, then getRequest. What someone says to it ("tell her Friday works", "the refund is booked"): tellAgent with their words, and the answer is written anew. When they give you its wording: sendAnswer.
- A fact or a rule for all answers to come: changeTopic, with released when they say that it is right. Something with an end, such as closed days: changeNotice.
- A call or a visit: createRequest, settled when they were told everything on the spot. Something nobody asked about: writeFirst. The same to many who wait: answerMany, never one by one.
- Whether it wrote anything wrong: read them the answers under lately in getToday, then judgeAnswer with what they say.
- How it went over some days: getNumbers, whose numbers are counted; never add up your own.`,
		MayFile: func(ctx context.Context, f files.File) error { return s.mayFile(ctx, f) },
		Short:   func(ctx context.Context, p desk.Proposal) app.Short { return s.short(ctx, p) },
		Waiting: func(ctx context.Context, _ *app.Kit) ([]app.Waiting, error) { return s.waiting(ctx) },
		Person: func(ctx context.Context, _ *app.Kit, ref string) (app.Somebody, error) {
			once.Do(s.careful) // the kit adds what this is about after Setup
			return s.somebody(ctx, ref)
		},
		PersonRef:  personRef,
		Periods:    func(ctx context.Context, _ *app.Kit) []app.Period { return s.periods(ctx) },
		Features:   func(ctx context.Context, _ *app.Kit) map[string]any { return s.features(ctx) },
		Public:     func(_ *app.Kit, mux *http.ServeMux) { s.public(mux) },
		Demo:       func(ctx context.Context, _ *app.Kit) error { return s.demo(ctx) },
		DemoPeople: demoPeople,
		DemoModel:  func(_ *app.Kit) http.RoundTripper { return &demoModel{think: demoThink, slow: 1200 * time.Millisecond} },
	}
}

func (s *Service) setup() error {
	op.Enum(s.R, gate.Kinds...)
	op.Enum(s.R, Working, You, Waiting, Done, Aside)
	op.Enum(s.R, ByMail, ByPage, ByPhone, ByAssistant, ByUs)
	whom(s.R)
	s.laying()
	s.naming()
	s.houseOps()
	s.boxOps()
	s.siteOps()
	s.sourceOps()
	s.topicOps()
	s.noticeOps()
	s.holidayOps()
	s.soonOps()
	s.privacyOps()
	s.partingOps()
	s.providerOps()
	s.tryOps()
	s.requestOps()
	s.joinOps()
	s.beginOps()
	s.endedOps()
	s.alongOps()
	s.answerOps()
	s.callOps()
	s.formOps()
	s.spellingOps()
	s.outsideOps()
	s.todayOps()
	s.spanOps()
	s.judgeOps()
	s.briefs()
	s.wayBack()
	s.work()
	s.Jobs.Every("mail", time.Minute, s.readBoxes)
	s.Jobs.Every("junk", 5*time.Minute, s.readJunk)
	s.Jobs.Every("due", 5*time.Minute, s.due)
	s.Jobs.Every("holidays", time.Hour, s.askHolidays)
	s.Jobs.Every("turnPrices", time.Hour, s.turnPrices)
	s.Jobs.Every("waves", 15*time.Minute, s.waves)
	s.Jobs.Every("stillOn", 10*time.Minute, s.stillOn)
	s.Jobs.Every("tongues", 5*time.Minute, s.tongues)
	s.Jobs.Every("sweep", time.Hour, s.sweep)
	s.Jobs.Every("forgetOld", 6*time.Hour, s.forgetOld)
	s.Jobs.Every("knowledge", 15*time.Minute, s.teach)
	s.Desk.Decided = s.decided
	s.R.ByName = true // every colleague an operation takes is one by name (op.Mate, op.Whose)
	s.Desk.Share(nil) // everyone here sees every customer, so also what is prepared for them
	return nil
}

// answers is where an answer to a mail from the app's own address goes: where customers write.
func (s *Service) answers(ctx context.Context) mail.Who {
	a, _ := store.One[string](ctx, s.DB, `SELECT address FROM box ORDER BY id LIMIT 1`)
	return mail.Who{Name: s.Company(ctx), Address: a}
}

// rule is the app itself acting by a fixed rule, in the company's language.
func (s *Service) rule(ctx context.Context) context.Context {
	return who.With(ctx, who.App(who.Rule, s.Lang()))
}

// auto is the agent acting with nobody there.
func (s *Service) auto(ctx context.Context) context.Context {
	return who.With(ctx, who.App(who.Auto, s.Lang()))
}

// now is a variable so the example can live through days.
var now = time.Now

// stamp is now as the database keeps it: what is stored goes by the same clock as what reads it later.
func stamp() string { return store.Time(now()) }
