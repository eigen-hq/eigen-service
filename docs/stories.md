# What people do with it

Each story is walked by a test in a browser (`npm run e2e`): in the example shop, where a stand-in answers
in place of a model. How good the words of a real model are, `TestModel` shows (S-30).

## The team

| | As someone who looks after customers, I want to | |
|---|---|---|
| T1 | send a prepared answer with one press, and get it back while it has not left | `team.spec.ts` |
| T2 | say what should be different, and get the answer rewritten | |
| T3 | answer the agent's question in one sentence instead of writing the mail | |
| T4 | let a customer know at once that someone is on it | |
| T5 | reach everyone who writes because of the same with one answer | |
| T6 | read over what the agent sent by itself, and have it put right | |
| T7 | hand a topic over, and take it back | |
| T8 | correct an address when an answer came back | |
| T9 | undo what I did | |
| T10 | note a call, and have the answer prepared like any other | |

## Their customers

| | As a customer, on my phone, I want to | |
|---|---|---|
| C1 | find the answer before I have to ask | `customers.spec.ts` |
| C2 | get an answer while I wait, and know that an AI wrote it | |
| C3 | reach a person when I ask for one | |
| C4 | hear at once when my address cannot be right | |

## The first day

| | As someone who opens it for the first time, I want to | |
|---|---|---|
| F1 | know the one thing to do first | `first.spec.ts` |
| F2 | tell it a fact, and find it kept | |
