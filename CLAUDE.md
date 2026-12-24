# Rules for coding agents

Read [`docs/concept.md`](docs/concept.md) first: decisions are numbered S-xx, a later one wins. The rules
of [eigen-platform](https://github.com/eigen-hq/eigen-platform/blob/main/CLAUDE.md) on UX, messages and
decisions hold here too. What is special here:

- **The model is never the wall.** Whether an answer leaves alone is decided in `internal/gate`, where a
  fact comes from in `internal/proof`. A prompt may ask for care; the code makes sure.
- **What people tell the agent internally never reaches a customer.** Only a topic's `tell`, the
  conversation and what the company says about itself are sources of an answer.
- **`kit/` is a copy** from eigen-crm (`scripts/kit.sh` there). Never change it here; a wish for it is a
  change there.
- **Everything is an operation** (`op.Add`): the page, the talk, assistants and other apps use the same
  ones. A button without one is a bug.
- **Both languages, both tones, 390 px, keyboard, no motion** for every screen. Look at it in
  `go run . demo` before handing over.
- Mail changes: run `TestLiveMail` (its comment says how). A rebuilt mailbox missed two bugs a real
  server showed.
- Language: English in code and docs; people read `t("Deutsch", "English")`.
