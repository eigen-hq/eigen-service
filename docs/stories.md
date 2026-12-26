# What people do with it

Each story is walked by a test in a browser (`npm run e2e`): in the example shop, where a stand-in answers
in place of a model; `KEYS=1 npm run e2e` walks all of them without a mouse. How good the words of a real model are, `TestModel` shows (S-30).

## The team

| | As someone who looks after customers, I want to | |
|---|---|---|
| T1 | send a prepared answer with one press, and get it back while it has not left | `team.spec.ts` |
| T2 | say what should be different, and get the answer rewritten; be interrupted, and find my half sentence again | |
| T3 | answer the agent's question in one sentence instead of writing the mail | |
| T4 | let a customer know at once that someone is on it | |
| T5 | reach everyone who writes because of the same with one answer, and take it back in time | |
| T6 | read over what the agent sent by itself, and have it put right | |
| T7 | hand a topic over, and take it back | |
| T8 | correct an address when an answer came back | |
| T9 | undo what I did | |
| T10 | note a call, and have the answer prepared like any other; of someone we know, not twice | |
| T11 | say yes in the evening to an answer that leaves in the morning | |
| T12 | get from the list of all that waits for me to the conversation it is about | |
| T13 | hand over a price list instead of typing it in, and see what it would change before it does | |
| T14 | tell a customer who did not ask something in one sentence, and read the mail before it leaves | |
| T15 | have the page for customers look like us without a designer, and choose another logo or color | |
| T16 | find what an answer promised on my list until it is done | |
| T17 | give a form or a drawing once and have it go along wherever it helps; be told when I forgot to attach something | |
| T18 | learn what would end a question for good, get the words for it, and hear later whether it helped | |
| T19 | give one answer to someone who asked twice, and part the two again when they were not the same | |
| T20 | have a supplier or the parcel service asked when only they know, and get the customer's answer written from their reply | |
| T21 | say once what I want to know every week, and find it on Today | |
| T22 | go on writing whoever comes in, find my words after a reload, and hear when a colleague was faster | |
| T23 | work with the keyboard alone, never send the next one unread by a quick second press, and take back the last step | |
| T24 | close a call I am writing down and find it again; have someone we know recognised by their name | |
| T25 | come back to my search and my place in the list, go on to the next who waits, and see on a phone what each one needs | |
| T26 | put something off and see when it comes back, with its draft | |
| T27 | give a request to a colleague with a word about it | |
| T28 | be told what I vouch for before I send it, and read a letter to its end | |
| T29 | see which topics want my yes, and say "not yet" | |
| T30 | choose how we sound with one tap, and take it back | |
| T31 | tell someone that their data is deleted, and have the deletion ready beside it; tell nothing to an address somebody only typed | |
| T32 | say once, before anyone asks, when we are there on the holidays that come | `zeit.spec.ts` |
| T33 | write down a price that changes on a day, and see what is told until then and after | |
| T34 | put right with everyone what was wrong in one answer, leave out whom I like, and get it back | |
| T35 | note what a supplier says on the phone, and have those who ask for it told | |
| T36 | note a call with who calls back, make it, and say in one sentence how it went | `anruf.spec.ts` |
| T37 | see danger before the agent has read it, and keep what I am typing when its answer comes | |
| T38 | see in the evening what we promised, who does it and whom to call | |
| T39 | read over what went out by itself | |
| T40 | have the slips taken out of my own words, or have them changed, and get them back | |
| T41 | note a second call while the first is half written, and one without a name; make one of two about the same order | |
| T42 | see what an answer promises in our name before I send it | `leitung.spec.ts` |
| T43 | read in one place what it never does alone, and add words of our own | |
| T44 | have whoever wants to be deleted hear it from us first, with only what is true | |
| T45 | be asked on the first day who our mail is with, not for its servers; hear while nobody can reach us, and open the page for customers with our name on it | |
| T46 | find what we tell people about something by any word of it, also with somebody on the phone; look at the example as each of its people | |
| T47 | say in one sentence how we are open around the holidays, and have each answer checked by its own day | Go: `tage_test.go` |
| T48 | get what people write into the form of our website as a request of theirs, whatever sends it | Go: `form_test.go`, `tage_test.go` |
| T49 | hear what to say while somebody is on the phone, first of all where it is dangerous, and be done with a call I answered on the spot | `anruf.spec.ts` |
| T54 | change a price once, right in the answer that waits with the old one if I like, and have it changed wherever else it stands | `leitung.spec.ts` |
| T55 | have what customers keep asking offered for the page, and be done with it after one yes | Go: `solved_test.go` |
| T56 | answer once by hand or in a word to the agent, and have the next one of its kind lie ready, also one that came just before | Go: `solved_test.go` |
| T53 | see what a customer wrote when the mail server took it for spam | Go: `solved_test.go` |
| T50 | say what an answer lacks and never have it lost, also when no new one comes | `laid_test.go` |
| T51 | give what is still to be done to a colleague or to a day, and never have it back on a day nobody is here | `team.spec.ts` |
| T52 | read in one line what the day came to | `anruf.spec.ts` |
| T57 | begin what I came for right on Today: a call, a message, days we are closed | `leitung.spec.ts` |
| T58 | have on the screen what I say yes to, without a press to read on | `leitung.spec.ts` |
| T59 | have one sentence fill a form (a call, a message, days we are closed, a new topic), see what it does before I press, change a thing where it stands, and have nothing move while I type | `leitung.spec.ts`, Go: `forms_test.go` |
| T60 | see what it assumed when it takes something down for me: a number or a name nobody said is marked | Go: `anruf_test.go` |
| T61 | answer the agent's question once, and have everyone who asks the same get a draft, also while keeping it still waits for my yes | Go: `solved_test.go` |
| T62 | trust what is not marked in a draft: a sentence nobody said about them or about us is taken out before I see it, or marked | Go: `second_test.go` |
| T63 | note a call from a number I know under another name, and find it under the name they gave | `anruf.spec.ts`, Go: `anruf_test.go` |
| T64 | be asked when somebody of a known name calls from another number, so that no answer goes to a stranger, and find the number they called from | `anruf.spec.ts`, Go: `whose_test.go` |
| T65 | name somebody I know and have it stand with them, and see where their answers go before another address holds | `anruf.spec.ts`, Go: `whose_test.go` |

## With one's own assistant

| | As someone who never opens the app but asks their own assistant, I want to | |
|---|---|---|
| A1 | hear what waits in the words of what a yes does, and say yes to exactly that | `assist.spec.ts` |
| A2 | change a price in one sentence, hear what goes for it, and confirm it there and then | |
| A3 | hear what was answered without me today, have a wrong one put right, and take that freedom back with a word | |
| A4 | find somebody whose name I only half remember, and hear what is still owed before they are deleted | |
| A5 | ask for something for a customer only our CRM or ERP knows, by the name I know | `elsewhere_test.go` |
| A6 | hear the whole of what a yes confirms, and which of the answers given without me were wrong | `team_test.go` |

## Their customers

| | As a customer, on my phone, I want to | |
|---|---|---|
| C1 | find the answer before I have to ask | `customers.spec.ts` |
| C2 | get an answer while I wait, know that an AI wrote it, and say what is missing when it did not help | |
| C3 | reach a person when I ask for one | |
| C4 | hear at once when my address cannot be right, and put it right when I notice later | |
| C5 | lose the connection, and still have asked once, with my photo, not never and not twice | |
| C6 | keep what I typed when I press something else, know when a photo did not make it, and find my way back | |
| C7 | close the corner of the shop's website with my phone's back button | |
| C8 | ask twice and get one answer, by mail, where nobody else reads it | |
| C9 | see that a person has it and by when they mostly answer, and find what they wrote where I look | |
| C10 | go to a person from the start, or leave my number and be called | |
| C11 | find what I typed after a reload, and my last question days later; have the device forget it | |
| C12 | see on the shop's website that my answer is there, without opening anything | |
| C13 | read the page in my language, one of nine, also when the shop writes in its own, with letters as large as I need | |
| C14 | go to a person or ask for a call after I sent my question, and stay with the person from then on | `kunde.spec.ts` |
| C15 | hear honestly when it takes longer, and not be smiled at when I tell of an accident | |
| C16 | read what we talked about on the phone, or when they tried to reach me; press a link, a mail address or a number in an answer | |
| C17 | find every question I asked on this phone, also a settled one, and ask the next one without typing my address again | |
| C18 | see at once that my long letter arrived, and use large letters without losing a button | |
| C19 | ask for my data to be deleted, and know that a word by mail from me is still missing | |
| C20 | hear when I mistype my number, when somebody tries again to call me, and read later what we agreed | |
| C21 | know that the shop is closed today and from when on somebody answers | |
| C22 | write my question and where the answer goes into one field, and show the address to nobody I pass the link to | |
| C23 | get my answer in the language I wrote in, however short my question is | Go: `solved_test.go` |

## The first day

| | As someone who opens it for the first time, I want to | |
|---|---|---|
| F1 | know the one thing to do first | `first.spec.ts` |
| F2 | tell it a fact, and find it kept | |
| F3 | hear what helps most next, once customers write: the mailbox first, and a slip in its address noticed | |
