# Eigen Service

Customer service that answers by itself. Mail to `contact@`, questions on your website, a note from a
phone call: the AI reads each one, looks up what your company says about it and writes the answer.
People decide what it may say alone, and look at what it is unsure of.

- **Every fact shows where it comes from.** Prices, dates, numbers and links in an answer are looked up
  by code in what you tell customers and in the conversation. What stands nowhere is marked, and such an
  answer never leaves by itself.
- **It earns trust, topic by topic.** At first you release every answer. After eight in a row that went
  out unchanged it asks whether it may answer this topic alone. One corrected answer, and it asks again.
- **It learns from what you do.** Change an answer or tell it something once, and it asks whether that
  holds from now on. It starts with the answers you already gave, your website, and the price list or FAQ
  you hand it.
- **It sees what many ask.** Seven people who cannot pay in the shop are one card and one answer to all.
- **Some things always go to a person:** someone could get hurt, law, data protection, money back,
  whoever asks for a person.
- **It says that it is an AI**, in every answer no person released.
- **It answers before the question.** Your page for customers shows what fits while they type, as a page
  or as a button on your website (one line, no cookies). It says who has a question and by when an answer
  mostly comes. Whoever would rather have a person gets one from the start, also by phone. Your customers'
  own AI assistants get the same.
- **Every language.** Customers write in theirs and get their answer in it. You read both in yours.
- **Ask it yourself.** Try any question as a customer would and see the answer, its sources, and whether it
  would leave alone.
- **People's data stays theirs.** Everything about someone as a file or deleted in one step. Settled
  requests go by themselves, after three years or the time you set, and what was no request after 30 days.
  Your page for customers says in plain words what happens with what they write.

Part of [Eigen](https://github.com/eigen-hq/eigen-platform), and a program of its own. German and
English. AGPL-3.0.

## Look at it

```sh
npm ci && npm run build
go run . demo          # http://localhost:8080, a bicycle shop with a week of mail
go run . demo -empty   # the first day
```

It needs no model: the example answers itself. With `MODEL_URL`, `MODEL_KEY` and `MODEL_DEFAULT` (any
OpenAI-compatible model) a real one does. The page for customers is at `/ask`, and the picture in the
corner makes you somebody else on the team.

## Run it

**In a cell:** install Eigen Service from the catalog. Sign-in, the model, mail, backups and updates
come from the cell. The first screen asks which address customers write to and connects it.
[`cell.yaml`](cell.yaml) is the manifest.

**Elsewhere:** the image `ghcr.io/eigen-hq/eigen-service` is one program with a SQLite database in
`/data`. It needs an OpenID Connect provider and a model:

| Variable | |
|---|---|
| `APP_URL` | its address, such as `https://service.example.com` |
| `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | sign-in, with the callback `/auth/callback` |
| `ADMIN_GROUP` | whose members connect mailboxes and set how long requests are kept (`cell-admins`) |
| `MODEL_URL`, `MODEL_KEY`, `MODEL_DEFAULT`, `MODEL_FAST` | the model, OpenAI-compatible |
| `COMPANY_NAME`, `COMPANY_LANG`, `TZ` | the company, `de` or `en`, its time zone |

The rest is in [`kit/README.md`](kit/README.md). Mailboxes are connected on the page, with IMAP and SMTP.

## Build it

| | |
|---|---|
| `internal/letter` | what kind of mail it is, and who wrote it |
| `internal/proof` | where each fact of an answer stands |
| `internal/gate` | whether an answer may leave alone |
| `internal/cause` | what many ask at once |
| `internal/service` | requests, answers, topics, mailboxes, the page for customers |
| `web` | the page, Svelte 5 on [eigen-ui](https://github.com/eigen-hq/eigen-ui) |
| `kit` | what all Eigen products share: a copy from eigen-crm, never changed here |

What it does and why: [`docs/concept.md`](docs/concept.md). Whatever a person can do on the page is an
operation (`internal/service`, `op.Add`), so an assistant can do it over MCP (`/mcp`) as well.

```sh
go vet ./... && go test ./...   # LIVE_MAIL runs one more against a real mail server
MODEL_URL=… MODEL_KEY=… go test ./internal/service -run TestModel -v   # forty requests against a real model
npm run gen                     # the page's types, after an operation changed
npm run check
npm run e2e                     # what people do with it (docs/stories.md), in a browser
```

A new version in `package.json`, merged to `main`, is a release: the workflow publishes the image and
names its digest, which the catalog of eigen-platform pins.
