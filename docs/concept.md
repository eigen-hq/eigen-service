# Concept

What this app is, how a request moves through it, and what is stored. Decisions are numbered (S-xx);
a later one wins over an earlier one.

## The job

A company of 5 to 200 people gets asked things: by mail to `contact@`, on its website, on the phone.
Today someone answers beside their real work, nobody knows who took what, and the same question is
answered for the hundredth time. What the company wants:

1. Everyone who asks gets a right and kind answer soon, and nobody is forgotten.
2. What was said once does not have to be said again.
3. What has to happen (a replacement, an appointment, a refund) happens, and the customer hears of it.
4. What makes people ask gets fixed, so they need not ask.

The AI does this work. People decide what it may say and do, look at what it is unsure of, and get
better numbers every week without doing more.

## Who uses it

| Who | Brings | Leaves with |
|---|---|---|
| Someone who answers customers beside their real work | "What needs me?" | A few decisions, each one tap: the answer is written, with where every fact in it comes from |
| The owner or whoever is responsible | "Is anyone waiting? Does it say the right things?" | One picture of who waits how long, and what the AI may do alone, topic by topic |
| The customer | A question, in their own words | An answer in their language, honest about who wrote it, and a person when they want one |
| An assistant or another app | "What does this customer have open with us?" | The same operations a person has (MCP) |

## What makes it different

- **S-01 Topics hold everything it knows.** A topic is what customers ask about: what I tell them,
  how I go about it, and whether I may answer alone. No separate knowledge base, rule editor or report:
  they are the same thing seen from three sides.
- **S-02 Every fact is traced, by code.** Numbers, dates, prices, addresses and links in an answer are
  looked up in what it may tell customers and in the conversation. What has no origin is marked, and
  such an answer never leaves by itself. The model's own word that it is sure counts for nothing.
- **S-03 Trust is earned per topic.** At first a person releases every answer. After eight in a row
  that went out unchanged, it asks whether it may answer this topic alone. One corrected answer, or a
  customer who comes back unhappy, and it goes back to asking, by itself, and says so.
- **S-04 It learns from what people do, not from forms.** Someone changes a draft: it asks once whether
  that holds for the future. Someone answers its question: the same. It starts by reading the mails
  the company already answered and its website, and writes the topics itself.
- **S-05 It keeps its word.** A promise in an answer ("we'll write by Friday") becomes a date it keeps.
- **S-06 It looks for the cause.** *Refined by S-69.* Many people asking the same is a fault somewhere else. It says which,
  and what would end it.
- **S-07 Two rings of knowledge.** What it tells customers comes only from what was released for them.
  Anything else (how we go about it, the company's knowledge, notes between colleagues) helps the
  person who reviews and never goes out by itself: a customer's mail can try to talk the model into
  anything, so the wall is in the code, not in the prompt.
- **S-08 Honest about being an AI.** An answer no person released says so in its last line, and how to
  reach a person. The code adds it and nothing switches it off (AI Act, article 50, in force since
  2026-08-02). An answer a person released carries that person's name.

## How a request moves

```
mail, web page, phone note, assistant
        |
   [rule] not a request?  bounce, autoreply, newsletter, own mail --> set aside, can be brought back
        |
   [rule] belongs to one there is?  --> goes on there
        |
   [AI] reads it: topic, what they want in one sentence, how urgent, language
        |
   [AI] looks: topic, earlier requests, the customer
        |
   +-- knows it ------> writes the answer --> [rule] may it leave alone? -- yes --> leaves after 2 min
   |                                                   |
   |                                                   no --> a person: send, change, or say what to do
   +-- does not ------> asks a colleague one question, then goes on, and asks if it may keep the answer
   |
   +-- only a person can --> hands over, with what it found
        |
   waits for the customer, or for the day it promised
        |
   done; a new mail opens it again
```

| State | Means | Who acts next |
|---|---|---|
| `working` | It reads, looks or writes | the AI |
| `you` | An answer, a question or a handover waits | a person |
| `waiting` | We answered, or wait for a day | the customer, or the clock |
| `done` | Nothing left | nobody |
| `aside` | Not a request | nobody |

**S-09 When an answer may leave alone** *(more reasons: S-67, S-75, S-94, S-95)* (`internal/gate`, one function, no model): the topic says so;
every fact has an origin in the topic's released text, the conversation or what the platform knows; the
request is of none of the kinds that always go to a person (law, data protection, cancellation of a
contract, money back, a complaint about a person, danger); the customer did not ask for a person; it
is not the third answer in a row to someone still asking; no attachment is unread; no colleague told
it something internally since our last answer; our mail server believes the sender, and it is no machine;
and that address got fewer than five such answers today. Where it answers alone, it does not get to
know how we go about it at all, and its answer quotes nothing: a sender is no proof of who asked.

**S-10 What always goes to a person** is a list in the code with the reason a person reads. Requests
for one's own data (GDPR, article 15 to 17) get their legal date of one month. People go on writing
below their greeting and between the lines they quote: that counts like the rest. In a signature only a
line about themselves ("I", "my") counts, so a lawyer who asks for opening hours is no legal matter.

**S-11 An answer that comes back was read by nobody.** A full mailbox is a matter of time: the answer goes
out again by itself after one day and after two more. An address that does not exist needs another one.
Whoever asked on the page sees there that the mail did not arrive and puts the address right, and the
answer follows without anyone here. Everyone else comes to a person as a card with the reason, the
address they probably meant (one they named themselves, or a provider missed by a letter) and their phone
number. The agent never sends to a guessed address: it may be a stranger's. Better still, it does not
happen: before a question is sent, the page asks about an address nothing arrives at. Our own mail
server may say no at once: about the customer's address, then all of this holds just the same; "later", then
the answer is offered again for a day; or about our own mailbox, then the customer's address is never blamed,
and the answer, which has its yes, leaves by itself as soon as the mailbox works. On the page the answer
stands in every one of these cases.

**S-12 The other apps are for the person who asks.** In the talk the agent looks into the CRM and the ERP
as that person and may do there what it may do here: what leaves the house waits there for a yes. When it
writes to a customer by itself, it does not look there: nobody would be there to say what of it a customer
may hear. In a talk it may have read a stranger's mail or an unpaid invoice right before it writes, so
code, not the prompt, keeps apart what a person wrote and what an AI wrote down for them: an answer with
something from a talk in it waits for a yes, a changed topic it answers alone or customers read on the page
waits until someone has read the change, and letting it answer a topic alone is always a card.

**S-13 Nobody releases what they cannot read.** People write in their own language and get their answer in
it. A request in another language than the company's comes with a translation, and so does the answer to
it: the one who releases it reads both side by side. The tracing of facts (S-02) reads what really leaves,
never the translation. Without a translation such an answer does not leave by itself.

**S-14 The best answer is the one before the question.** The page for customers shows released topics while
someone types, picked by a rule and not by the model: enough of the words of the question must stand in the
topic, otherwise it shows nothing. A person decides per topic whether it stands there. What was found and
helped counts as an answer that nobody had to write. The same page is a button on the company's website: one
line, no cookies, nothing loaded before someone presses it or waits for an answer there (S-53).

**S-15 Customers have assistants too.** An assistant of a customer finds the same answers and asks on behalf
of its person, over MCP at `/ask/mcp` or by reading `/ask.md`. It sees what the page shows, and nothing
else. It proves an address the same way: the answer goes there by mail.

**S-16 Waiting is told honestly.** *Refined by S-89.* The page says by when an answer mostly comes (S-51), never a promise. Where the
company wants it, whoever waits for a person longer than a set number of hours gets one short mail: the message is
here, a person answers, and mostly by when. It is a fixed text in the company's tone, once per request and never at
night. Who writes of something dangerous gets it at once, at any hour, with what to leave until somebody looked at it.

**S-17 Some things are true only for a while.** *Refined by S-70.* Closed days or a delay are a notice with an end: it goes
into every answer it matters to, stands on the page for customers, and ends by itself. A topic never holds
what is wrong next week.

**S-18 See it before you trust it.** Anyone can ask as a customer would and sees the answer, where each fact
comes from and whether it would leave alone. A trial goes the way a real question goes, with the same model
and the same gate, and keeps and sends nothing.

**S-19 People's data has three steps, and each is one tap.** *Refined by S-71, S-74.* Everything about someone in one readable file
to send them, everything about someone deleted for good, and everything settled deleted after a time the
company sets (S-24). What was learned stays: topics hold no one's data. The mailbox is the company's own and is
left alone.

**S-20 Who else reads along is shown.** Whoever stood in copy stands in copy of the answer, and the one who
releases it sees that before it leaves and can take them out. An answer the agent sends by itself goes only
to the one who asked: anyone can copy anyone in.

**S-21 Whom people set aside twice stays aside.** A sender from whom people here set aside two mails, and
never kept one, is no request the third time either. No model is asked, and one tap brings it back.

**S-22 A sender is a claim, and we say how good it is.** *Refined by S-111.* Anyone can type anyone's address on the page, and a
mail says what its sender wrote. The card names the address an answer goes to, what it was before, whether it
was only typed, who gets a copy and what goes along: the yes counts for exactly that. A page's link shows only
what was asked and answered there. A mail from someone else in a conversation is a request of its own. Changing
the address of a customer is a step of its own (`changeAddress`), and an AI that does it waits for a yes.

**S-23 No mail stops the mailbox.** Mails are read one by one. Which one is being opened is written down first,
so one that brings the reading down is tried twice, then stepped over, and a person gets a card that says who
wrote and where the mail lies. An attachment that is too big or one too many is named, and an answer waits.

**S-24 Data goes by itself.** What is settled is deleted after three years, because claims end then by law; what
was no request after 30 days. The company can change the first, and the settings say why it is what it is. A
collected file about a person (S-19) is gone after a month.
Deleted by law means everywhere: also what colleagues said to the agent about this person, prepared answers, what
still waited to be done, and what the disk keeps of a deleted row. What two people of one name may both be meant by
stays. A file somebody only gave the agent is theirs; everyone sees it once it goes along with an answer or a topic.

**S-25 The page says what happens to a question.** *Refined by S-97.* In plain words, before anyone sends it: who reads it, that an
AI does, how long it is kept, where the company's own privacy text and imprint are. The links are found on the
company's website and can be set by hand.

**S-26 Silence is an answer too.** Where a customer would worry or do the wrong thing until a colleague is
done, the agent writes a word for the meantime beside its question or task: we are on it, do this until then.
One press sends it (`sendWord`); it names no result, the request stays open, the answer follows.

**S-27 What a colleague says wins, also over an answer on its way.** A note takes back the agent's own answer
that has not left yet, and the agent writes a new one with it. What a colleague released stays.

**S-28 An answer can carry a task.** What someone has to do beside it (a label, a letter for the lawyer)
stands on the card, and such an answer never leaves unread: nobody else would hear of the task. Once the answer is
out the task stays on the list by itself until someone says it is done, or takes the answer back. What has to be
looked at *before* it leaves is said apart from that, on the card and to the agent's own gate.

**S-29 Looked up in the customer's language.** Numbers, days, hours and money are recognised in nine languages,
words for them included, and sums of proved amounts are worked out. What is not recognised waits for a person.

**S-30 Prompts are tested like code.** `TestModel` plays forty requests, from a typo to a lawyer, against
whatever model `MODEL_URL` names, and writes down what it would have said. Change a prompt: run it.

**S-31 What nobody read is read over, a little.** Of the answers that left alone the agent lays one out now and
then: three when it begins with a topic or the topic changed, then one every two weeks, never more than three a
day. "Not right" takes the topic back into asking first, teaches the agent, and writes the customer what is right.
A customer who says it helped has read it over for us.

**S-32 What waits for people is told in one place.** `listWaiting` names every decision, every request nobody
could prepare an answer for, and a mailbox that no longer opens (after a quarter of an hour: a mail server that
starts anew is nobody's work). A letter is read before it goes, so its yes is given here; short questions are
answered where they are listed. Danger and many asking the same are urgent, the rest can wait for the morning.

**S-33 A yes can be for the morning.** Someone who reads at eleven at night agrees now, and the answer leaves at
eight. Until then it stands under "leaves later", can be sent at once or taken back, and a customer who writes
again in between takes the yes with them.

**S-34 Nobody's holiday stops a customer.** *Narrowed by S-87.* Everyone who may open the app sees every request and may decide it,
also one that belongs to a colleague. The card says whose it is.

**S-35 Looking into the other apps is one press.** Where an answer hangs on an order or an invoice, a button has the
agent look into the CRM and the ERP as the person who pressed it, in the talk beside the request (S-12 holds).

**S-36 What a company has written down already, nobody types in again.** A price list, terms or a page of questions
and answers, handed over as a file, by an assistant as text, or read on the website, becomes topics to confirm.
What someone confirmed before changes only with their yes, and the card shows which sentence is new and which one
goes, also when a colleague said it in passing or it came out of an old answer. Prices from a later day on stand beside today's until then. What is for colleagues only never reaches `tell`.

**S-37 We may write first, one person to one person.** A bike is ready, an appointment has to move: a colleague
says so in a sentence, the agent writes the mail with its subject, and it always waits for a yes, whatever a topic
is trusted with. Nobody waits for such a mail, so it counts neither as a request nor in how fast we answer, and
nothing is learned from it. When the customer writes back it goes on like any request. It is no mailing: one
customer at a time, and nothing is advertised.

**S-38 "Today" ends at midnight.** An answer may lie there over night, or leave tomorrow at eight. The code looks at
its days by the calendar: a weekday that is not the date beside it is said before anyone sends it, and so is a
"today" or "tomorrow" written on another day. In the morning the agent writes such answers anew by itself.

**S-39 The page for customers looks like the company.** Whoever follows a link from a website should see that they are
still in the same house. The agent takes the logo from the website it reads anyway, and the color out of the logo; the
button on the website wears it too. Words stay readable in any color, by day and by night: the code reckons what
stands on a button, nobody has to. Another logo, another color or none at all is one press in the settings or one
sentence. It keeps nothing of the website but that one picture, and customers get it from here, so the page still
asks no other address for anything.

**S-40 What someone typed is theirs until it is sent.** *Amended by S-60.* Half an answer is still there after one looked at something
else, or somebody came in; it lives in the open page only. A customer whose connection breaks is told that the
message leaves by itself when it is back, and it does, once: the page gives each message a key, and what comes twice
is taken in once. A photo that did not make it is said before the words go without it. Nothing is cut silently.

**S-41 One yes to many can be taken back like any other.** *Refined by S-82.* Until the mails leave, one press brings all of them back as
one thing to decide. What had left already is said.

**S-42 What we always send along goes along by itself.** A form, a manual, a drawing belong to a topic like its
facts. The agent attaches them where a customer needs them, and customers find them beside the answer on their page.
Someone attaches the same file by hand a second time: it asks once whether it should do that from now on. The code
sees to the rest: no other file ever leaves without a person, what one customer sent or got goes to nobody else, and
nothing leaves that says "attached" with nothing attached. Who writes "attached" themselves and forgets the file hears it before the mail is gone.

**S-43 It stays until fewer ask.** *Refined by S-109.* Where words on the website would end a question (S-06), they lie ready to be
copied, and every fact in them stands in the topic, or they are not shown. "It is done" is the yes. Two weeks later
the agent looks and says what it sees: a third fewer or better, and it helped; else it thinks again, knows what was
tried, and recommends something else.

**S-44 Two requests about one matter get one answer.** Who hears nothing writes again, or calls. Mails from one
address and calls a colleague noted, about the same matter, the agent joins by itself. Where one came on the page,
nobody has proved that both are theirs: there it says so, keeps its answer back while the other one waits, and a
person joins them with one press. Either number leads to the one that stays, and they can be parted again at any time. What was
asked on the page shows from then on only what was said there before; the answer comes by mail alone (S-22).

**S-45 Numbers for any days.** "How did December go?" is a question in the line at the bottom, not a page of charts:
the agent, and any assistant, counts any days and compares them with as many before. It counts the team as a whole,
never one colleague.

**S-46 It asks whoever knows.** Half of what a team does for a customer is asking someone else: the parcel service,
the wholesaler, the maker. The agent writes that mail, a person reads it and sends it with one press, and the
customer hears in the same moment that we are asking. What comes back lands in the request, seen only by us, and the
answer is written with it. If nobody answers in time it says so and asks once more, then a colleague calls.
The agent writes only to addresses that stand in a topic, in a colleague's note, that we asked before, or that
whoever we asked sent us on to (the card says so); never to one only the customer named. An answer that rests on
what someone outside wrote never leaves by itself, and a price they ask of us is not shown to the customer. We leave
out what others do here: a thread inside the thread with a status of its own ("side conversations"). There is one
conversation, and it says whom it is waiting for. *Learned from:* Zendesk's side conversations, Front.

**S-47 Standing orders.** "Tell me every Friday who is still waiting" is said once, in the line or in the settings.
What it finds lies on Today for whoever ordered it, not for the team. This takes the place of a page of reports.

**S-48 What helps most next.** *Amended by S-66.* With the mailbox connected the first screen is gone, and an agent that knows nothing
asks a person about every question. So Today says the one thing that changes that: the website or a file, then the
page where customers ask once there is something to show on it. Never both, and "Not now" is heard. While it answers
nothing by itself, Today shows what was answered together instead of "0 %".

**S-49 What a person has stays with a person.** *Narrowed by S-77, refined by S-88.* Once someone here has a question, its page says so until their
message stands there, also while the agent reads what was added or an answer is about to leave. A person's message is
nobody's to judge: the page says who wrote and lets one write back. Only the agent's answers are asked about, and "that
did not help" asks what is missing before a person gets it. A person's mail carries the link to the conversation like
the agent's, where the question came from the page and nobody else reads along, and is signed once: what they typed
under it themselves is not added again.

**S-50 An address is checked before something is promised to it.** *Refined by S-89, S-110.* One without a real ending is asked about like a
known typo, and it cannot be confirmed as it is. As long as nothing left, whoever holds the link puts their address
right on the page: it was they who typed it. After that only an address where our mail came back can be changed there
(S-22 for everything else).

**S-51 By when, not how long.** From the answers people here gave in the past eight weeks we know on which days and in
which hours somebody answers, and how much of that time an answer takes. So the page says "mostly by tomorrow noon", at
night, on a Friday and over days a notice says are closed. Common holidays count as closed unless somebody wrote on
that day. Too few answers to go by: it says nothing. When the time is over, it says that it takes longer. We leave
out opening hours as a setting: they would be one more thing to keep right.

**S-52 The page in the other language.** What it shows of topics, notices and the greeting is translated once in the
background, and again only when the text changes. Code checks every fact of it against the original (S-02); a
translation that says more or less is not shown. Until there is one, the original stands there and is marked as what it
is, so a screen reader reads it right.

**S-53 What stays on the device.** *Refined by S-90.* What someone types, until it is sent or the tab closes; the link to their last
question, for 30 days or until they are done with it, so they find back and the button on the website can say that the
answer is there. The website itself learns only that something is awaited, never what or the link. Nothing before
someone writes, no cookie, and the page says so and forgets it on request.

**S-54 A person first, for whoever wants one.** *Refined by S-88, S-89, S-110.* The way to a person stands beside the question, not after an answer that
did not help, and with it the company's phone number if it wants that there. Who asks for a person can leave a number
instead of an address: nothing is answered by itself then, and the card says that they want a call.

**S-55 The page addresses nobody.** Some companies say "du" to their customers, others "Sie". The page's own sentences
work without either, so there is nothing to set and nothing to get wrong; a test watches over it. What the company
writes and what the agent answers sounds as the company does.

**S-56 Nothing leaves without what belongs to it.** A question goes off as it stands at that moment, with every file that
was still on its way. Without the connection it waits and leaves by itself, once. That a file stays behind is
theirs to say.

**S-60 What lies open stays open.** *Amended by S-84.* Whoever is reading or writing keeps the card until it is settled or they leave it.
Who comes in meanwhile goes on top of the list and is marked. When a colleague settled it first, one line says so and
the next card comes; with words typed, the card stays, says who was faster, and shows what they wrote. Half an answer,
a call half written down and a message half begun live in the browser's tab until they are sent or dropped, also over a
reload, never longer and never on the server: nobody else sees what was not said (this replaces "in the open page
only" in S-40).

**S-61 A yes counts for what was on the screen.** *Extended by S-118.* A card that has just come takes no yes for a second: the hand that
sent the last one is still on the key. As long as the end of a letter was not on the screen, its button says "Read on"
and scrolls. A letter short enough costs nothing. Nothing here waits for a person who has read.

**S-62 What stands nowhere leaves on somebody's word, and the button says so.** "180 € is right, send" instead of
"Send": the one who presses it vouches for that. The row in the list is marked before one opens it.

**S-63 The keyboard is enough.** Ctrl+Enter is the yes from anywhere on the page, J and K go on and back, "?" shows
the rest, and Ctrl+Z outside a text takes back the last step, all of it for an answer to many. Single letters work only
while nobody types, and one switch turns them off for whoever talks to the computer (WCAG 2.1.4). We leave out what
others do here: a palette of commands. The line at the bottom takes words.

**S-64 A count is said as what is still missing.** *Refined by S-106.* "3 of 8 right" was read as a bad grade; "5 more, then I ask you" is
what it means. Topics begin with what wants a yes. Switching off answering alone, or "keep showing me each", is a "not
yet" for the agent: it takes the longer streak before it asks again.

**S-65 A word goes along to a colleague, and only to them.** Giving a request to someone takes a sentence with it ("look
whether L is still there"). It stands on their card. The agent does not read it, writes nothing because of it, and it
proves no fact: what is for the agent is said to the agent.

**S-66 The mailbox comes first.** One question from the page is no reason to stop asking for the mailbox: customers write
there already. Until it is connected it is the first of the steps of S-48. An address that misses a provider by a letter
is asked about before anything is tried, so a stranger's server does not get the password; servers and ports come only when
nothing else helps.

**S-67 What does not leave alone, even from a topic that may.** *Refined by S-80, S-94, S-95.* Complaints, faulty goods and guarantee claims are of the
kinds of S-10: the first word after a disappointment is a person's. An answer also waits when it passes over
something that was asked, when it says "come by" while a notice says closed, when it promises what somebody
here has to do (lend, fetch, set aside, pay, call), and as long as something is still open for this customer. The second
look says what was passed over or promised; the closed days and the open tasks are found by code.

**S-68 Joining settles nothing.** What was still to be done, asked or agreed for two requests stays when they become one, and
when they are parted again. A task ends when somebody says it is done, not when a new mail comes.

**S-69 One answer reaches only those it settles.** *Refined by S-129.* Many requests in one topic are not one cause: "delivery is late" and "do you
deliver to Austria" are both about shipping. The cause names whom it is about, only they stand on the card for all, and
the others are answered one by one. With fewer than two waiting there is no such card.

**S-70 A notice reads its own days.** *Refined by S-80, S-99.* "Closed from 2 to 6 January" ends on the 6th without anyone filling in a date, and
the card says which days were understood. One about days that have passed is refused with the reason. When another
holds on the same days, it is named, so that customers do not read two that contradict each other.

**S-71 Whoever wants their data gone gets it gone.** *Refined by S-96.* The answer says so, and the deletion lies ready beside it once it
has left: nothing is said that nobody does. An answer still on its way goes out before all is deleted, so "all is
deleted" arrives. The card says how much it is. Where the address was only typed on the page, anyone may
have asked in that name: the answer asks them to reply by mail first, and neither tells nor attaches anything.

**S-72 The search finds the best first.** *Refined by S-93.* Requests with more of the words come first, a number finds exactly that request
or phone, and each hit shows the line it stands in. When nothing is found but a topic knows the words, it says so.

**S-73 An assistant hears what its person will see, and confirms nothing.** *Refined by S-79, S-92.* What a person's assistant prepares answers with
whom it goes to, who gets a copy, what stands nowhere and why it waits, the same as on the page. What it writes into
a topic is a draft until a person has read it here, whatever the assistant says about that. This holds
in the code, for the agent in the app and for assistants over MCP alike.

**S-74 The rights on data are the same in every product.** *Refined by S-96.* The app says once what there is about a customer
(`person.go`), and the kit makes the rest of it: a copy to read and to take elsewhere with all files (`exportPerson`), a
look at what goes and what is better done before (`lookAtForgetting`), and the deleting (`forgetPerson`). People who
work here get their own data in the settings. A copy goes along with an answer only to the one it is about, and not
before a mail has come from their address. The code sees to that, whoever attaches it.

**S-75 What leaves alone rests on what a person confirmed.** *Refined by S-81, S-107.* An answer nobody reads takes its facts from confirmed topics,
the conversation, and what the company says about itself. A note an assistant wrote down, a topic an AI has changed and a
text shown only on the page wait for a person's yes first. Where an answer is written in another language than the
company's, both versions are checked, and the check of what is in the files covers the text a model could read of them.

**S-76 Everyone who writes has a share.** Reading and answering costs money, and the page is open to all. What one mailbox,
one network and one request set in motion within an hour has a limit. Mail past it is kept and read later by itself; on
the page someone hears it at once, with the way by mail. Everyone else is served as before.

**S-77 An address is proved by a mail from it.** *Refined by S-100.* Typed on the page, filled into a website's form, or sent through a server
that does not vouch for it: that is a claim, and the card says which. A claim gets an answer, but no data about a
person, and it moves into no other request by itself. From the first mail on, the page shows only what was asked and
answered there before, and says that the rest comes by mail (this narrows S-49).

**S-78 Which mailbox is read is a yes.** Connecting, renaming and disconnecting a mailbox decides who reads what customers write
and in whose name we answer. An assistant can prepare it; an admin says yes to a card that names the address.

**S-79 A yes is given where the person is.** Where the program of someone's assistant can ask, it asks there: whom the
answer goes to, its whole text, what stands nowhere and why it would wait here. The yes counts for these words and no
others. What is too long to read in a small window waits as a card here. What cannot work is said before anyone is
asked. Requests, topics and customers go by their names there, and where a name fits several, they are listed.

**S-80 A holiday nobody spoke of is no ordinary Saturday.** *Refined by S-99.* The hours of a topic are those of ordinary weeks. An answer that
has somebody come, wait or count on us on a public holiday waits, with the day as its reason, until somebody here has said how
it is then. From two weeks ahead one card asks it for all holidays that lie together, with one press for what is usual; it
asks only where customers come or rely on hours, and only once (`sayHolidays`). Holidays of single states are asked about,
never claimed. Closed days are compared day by day with what an answer offers, and what lies ready is written anew
once such a day is known. What a colleague typed stays, with the reason on it.

**S-81 A price that changes on a day changes on that day.** *Refined by S-100, S-108.* A topic may say "69 €, from 1 January 75 €". Until then the new
price leaves only with its day, afterwards the old one no longer leaves at all. When the day has come the agent takes
the old price out of the topic by itself. A model writes the text, the code checks that nothing else went or came, and
only then the topic stays confirmed. It says so, and one press takes it back. If the text cannot be changed like that, it stays as it is.

**S-82 A mistake is looked for wherever else it was told.** When an answer that left alone was not right, the agent reads what it
wrote others on that topic since the topic last changed, at most 30 days and 40 answers back. One card names whom it told the
same wrong thing and shows what they would read; each can be taken out, and nothing leaves without a yes. Whether it was
wrong is judged for each of them by what they had asked: the same words can be right for one and wrong for another. Who has
written since gets it with their own answer, and whose request was done does not wait again.

**S-83 News is no question.** A supplier calls because the brake pads come later: a colleague notes it, nobody waits for an
answer, and it is set aside. One card asks whether customers may know, names the last day it is told (two weeks, if nobody
named one) and who is asking for just that right now; their answers are written anew. This holds for calls a colleague noted,
not for mail: what a stranger writes is no news.

**S-84 Nobody's work waits for a model.** While the agent still writes, or no model answers at all, colleagues can tell it
something, write themselves, call, or hand the request on. What presses is on Today at once, as code sees it: danger in
the words, someone who wants a person or a call, what a colleague marked urgent, what is due today, and whatever took
longer than four minutes. When the prepared answer comes, the same card fills up; whoever is typing there keeps their
words and hears that the other is ready too. Today says how many need a person and how many the agent is still at.

**S-85 A call is a call.** *Refined by S-105.* Whoever left no address, or is to be called back, gets no letter: the card says whom to call, the
number, who does it and by when, and below it what can be said. "We spoke" takes one sentence that stays inside; a day
in it is the day it comes back, else it is settled. "No answer" brings it back in an hour or two, at the latest the next
working morning. The same is one press on every request, for whoever just called without being asked. What such an
answer says counts as told only once someone has said so. A noted call is a colleague's note, not the customer's words.
Who calls back and when is read from the note by code: a name only where one person here has it, a day only when it is
still to come.

**S-86 What was promised stands in one place.** "Promised" lists every request with a day and every open task, by day, with who
does it and the number to call; Today names what is due until tomorrow in one line. An answer someone writes themselves
keeps the task and the day of the card it replaces, unless they say it is done. Where a text says that we do something by
a day and nothing is noted for it, the page offers to remind, and an assistant is told.

**S-87 A card is not one person's for long** (narrows S-34)**.** What belongs to a colleague and has lain there for more than a
working day is shown to everyone, with since when, and one press takes it over.

**S-88 Once a person, always a person.** Who asked for one, wanted a call or got a message from one on the page is never
handed back to the machine: the page says a person has it, by first name once somebody took it, and no answer to what
they add leaves alone. That is a mark on the request of its own (`person`) and no reason to look at it like the kinds
are, for a thank-you must still close it quietly; a message of nothing but thanks is known by its words, and no model
reads it. By mail it holds for whoever asked for a person, not for everyone a person ever wrote to.

**S-89 After sending, nobody is stuck.** While someone waits, the way to a person, to a call and the company's number
stay beside what happens now, which stands above their question. After two minutes without the agent's answer the page
says that it takes longer today and may be closed. As long as nothing went out, a mail address can become a number to
call and a number an address; once our mail with the link is out, a number is something they write to us. A call is
told when there was one: when we tried, when we talked, and as text only the answer somebody had released for it,
never what a colleague noted. Where their words tell of danger or anger (`gate.Signs`, by code), no face smiles, and
one sentence says we are sorry, which promises and admits nothing.

**S-90 The way back stays.** The device keeps the links to all questions asked on it for 30 days, also of those that were
settled, until someone has them forgotten; the page lists them, the one with news first. It keeps no address and no
number: the next question goes where the last one went because its link says so to the server, and the page shows where
in part, with a way to change it.

**S-91 A card is called what its yes does.** *Refined by S-104.* Whoever says yes on the phone or to their assistant hears the title and
nothing else: "Write to Mehmet Aydın: we have 6 pairs left … (“6” stands nowhere)", "Done? Write on the pages …",
"May I answer “Shipping” by myself again?". The news that led to it ("7 people cannot pay by card") heads the card on the
page and begins its reason everywhere else. Where a title alone may be taken for something else, `yes` says it: a question is
not answered with a yes, a task is only ticked off. An assistant reads the big answers in short (`brief.go`): what tells
what is easy, what is wrong and whom it is about stays, what only the page draws goes. Each is the whole answer with
fields left out, so a new field comes along by itself.

**S-92 A fact is confirmed where it is said, a freedom taken back at once.** *Refined by S-107, S-108.* "From January a check-up costs 75 €" to an
assistant asks back with the very sentences that are new and what goes for them; the yes confirms these and nothing
else: whether the agent answers alone stays a question of its own, asked with how many answers went out as they were and how
many were changed. Until the yes the old sentences hold. One sentence is added or replaced without the rest (`add`,
`replace`), and what a change loses is said (`lost`). Letting the agent ask first again needs no yes. A ready answer stays at
hand while a new one is written, and is back when none comes. Before somebody is deleted, what is still owed is said first.

**S-93 What is said is found, what is close is offered.** Short words and days ("27.", "E3", "61 cm") are found where they
stand on their own. A name nobody has here (Hartwig) answers with those who are called nearly that, on the page and to an
assistant, and is never taken for one of them: whose data goes or who gets a mail is not guessed. A topic is found in the
plural, too, and one named by its title is that topic, never a second one of the same name.

**S-94 A yes to an answer is a yes to what it promises.** Whoever writes an answer names the phrases in it by which
somebody here has to do or give something ("we fetch it", "you get a loan bike"). The code keeps only those that stand in
the text word for word and that nothing we tell customers says just so (`vows.go`). They are marked in the letter like
a number that stands nowhere, and the card asks: "Promised: ... Will you keep that?" Such an answer never leaves alone. No
second model is asked for it. The line under a letter says in words what was looked up and where, and never that all of
it is vouched for.

**S-95 What it never does alone stands in one place.** The settings list the fixed kinds with their reasons, read from the
gate itself, so the list cannot say something else than the code does. The company adds words of its own ("discount",
"loan bike"): an answer waits when one stands in what the customer asks or in what we write, inside longer words, too.
Nothing in a prompt decides it.

**S-96 They hear it before they go, and only what is true.** An answer in the company's own tone, from the address they wrote
to, leaves right before somebody is deleted (`partingWords`, `sendAnswer`, `forgetPerson`). It says what goes here, and only where they
bought something that invoices are kept elsewhere for as long as the law wants. It never says that there was nothing
more. Before the yes stands what is still open for them, what was promised, and whether their address was only ever
typed. The letter of the kit, to be carried by hand, is left for where nothing can leave from here.

**S-97 The first day asks what people know.** Where the servers of a mailbox are not found by themselves, it asks who the
mail is with (`providers.go`, one table of names and what each provider publishes), and for servers only at the very
end. The page for customers opens only with the company's name on it, and before it opens it says that the imprint or the privacy
notice is missing. As long as neither a mailbox nor that page is connected, Today says so first. One switch changes one thing:
letting a topic be answered alone does not put it on the page. What we know is found by any word in it, with the sentence
that says it (`findTopics`), in the search line and while somebody is on the phone.

**S-98 Whom the company knows, this app finds.** "Take down a request for Hotel Adler" names somebody the CRM or the ERP
knows, though they never wrote here. A name nobody here has is looked up there, as the person who asks and with their
rights, and comes along with address, phone and company. Called exactly so goes before nearly so, whoever can be written
to before who cannot, and between two it asks. A mail address nobody knows is somebody new. Any app with `findPeople`,
`findCompanies` or `listPartners` will do, and without one everything works as before. What is found here says where it
opens, so that one search over the whole cell leads to it.

**S-99 A notice is read day by day.** "Closed on the 25th and 26th, on the 29th as usual, on New Year's Eve from 10 to 1" says
something else of each day. Code takes it apart: closed, other hours, or as always, and an answer hears only what holds on
its own day, in the words of the notice. Of two statements the one that names fewer days counts. Friday, said on a Friday, is
the one in a week, and "Friday next week" is that day. Where an answer names no day, one line lists the days that differ
instead of repeating the notice. The evenings before a holiday nobody has spoken of are told to the model as open questions.

**S-100 What fits is looked for where people put it.** A day the customer asked about is theirs in any spelling ("am 27. und
28."), and whoever puts something right may name what we had written, also without its unit ("5 to 7 working days, not 2 to
4"). A new price reaches whoever comes from its day on, and what lies ready with the price from before is written anew, as with
closed days; what a colleague typed stays. A form of our website that names nobody to answer (no Reply-To) is a request of the
one who filled it in, by the fields in its text; with a number only it is a call. That stays a claim (S-77). What our
website writes otherwise waits for a person. Beside a number that stands nowhere the letter says that only numbers, days and
prices were looked up.

**S-101 Whoever waits hears why nothing comes, and what is theirs to do.** An answer the page must not show is announced
there: it is in our mail, and where that mail wants a word back (their data, an address that was only typed), the page says
to reply to it, for as long as we wait for that. What stood on the page before stays. On a day nobody is here, by a
notice or a public holiday, the page says that and from when on somebody is again, before one asks and beside the number
to call. No sentence there promises "now": it says by when a person mostly answers, or nothing.

**S-102 A call ends with what was agreed.** A number that lacks digits is asked about before anybody waits for a call that
cannot come. After a missed call the page says about when we try again. Whoever notes a call can have it confirmed in
writing: the agent writes it from the note, a person says yes, and it goes by mail or, where only a number was left, onto
the page they asked on. The note itself stays inside. Where words tell of danger, the page says at once not to use the
thing, and the number for an emergency.

**S-103 The page speaks the language of whoever asks.** Nine of them: German and English stand side by side in the code as
everywhere; French, Italian, Spanish, Dutch, Polish, Portuguese and Turkish have a table each, loaded only where a browser
wants it. What we say about by when is made in all nine by the server, for the page and for the mail that a message is here.
A sentence without its translation does not build, and a fault the page can show fails a test. The company's own texts,
its answers and notices, stay in its two languages (S-15), and an answer comes in the language the question was in. These
translations are fixed words nobody approves one by one, so they address nobody and promise nothing the German does not.

**S-104 What people say is never lost, and what they confirm is all there.** Somebody says what an answer lacks, and no new one
comes: the old one lies there again, but with what was said on top, "Try again" as its button and "Send all the same" beside it. It
does not count as ready and never leaves alone, and an assistant hears the same. Whoever rewrites has the old answer before them
and changes only what was asked for: the apology and what we offered stay word for word. A text one says yes to is never cut:
where it is too long for a title it stands below it, whole. A card somebody just asked for in the talk is the first on Today.

**S-105 Answered on the spot is answered.** A call noted with "Answered already", or with a note that ends so ("told her both"),
is kept and done with: nobody calls back, nothing is written, and it counts as answered on the phone; Today says in one line
what the day came to. While a colleague types, the form shows a sentence for each thing the caller asks, three at most. Where
the words tell of danger, code puts above them what to say first: stop using it, and 112 with fire, smoke or anyone hurt. The
card says it, too, until somebody has spoken to them. What is still to be done after an answer goes to a colleague or to a day
like any other card, and what is put off comes back on a day somebody is here.

**S-106 No question without something to say yes to.** A topic with no text asks what holds, and nothing can confirm it. After an
answer that was not right the agent does not ask at once whether it may go on alone: the count begins anew, and the message
says that every answer on this topic is shown first again.

**S-107 Who says it has confirmed it.** Somebody notes on the page what holds for a topic that had nothing to tell, or writes the
answer to a question nobody had an answer for: what they said is what the topic tells from then on, and no second question asks
whether it is right. That holds only for a person's own words in the app, for a text that was empty, and never where the topic
answers alone or stands on the page. What an assistant or the agent made of it is asked about as before. An answer written with
no draft before it teaches as much as a corrected one: the fifth of the same kind is no longer typed.

**S-108 A price changes everywhere it stands.** *Refined by S-112.* Somebody puts in a new price, and other topics still tell the old one. The app
looks for it by code and shows each place with the sentence as it would read, right where the change is made. What speaks of the
same thing is ticked, what may be another thing at the same price is shown and left alone. One yes changes them together, one
undo brings them back together. A card, the talk and an assistant do the same, and name each place in what one says yes to.

**S-109 What is asked again and again is offered for the page.** Four customers in 30 days got the same topic's answer from people,
and the page does not show it: the agent lays it ready with the words customers would read, once, with the number as the reason. A
yes puts it there. A no holds for 90 days, and what somebody took off the page is never offered again.

**S-110 One question, one press.** *Refined by S-113.* Question and address stand on one page for customers: the address appears while they type, one
written in the question fills it in, and one button sends. What the page knows already is shown above it as they write, so whoever
finds the answer there never gets to the button.

**S-111 What the mail server takes for spam is looked through.** A complaint can lie in the spam folder for weeks while its writer
waits. Every five minutes the agent looks through the one of each mailbox. Whoever we know and whoever answers us comes in at once;
of the others a model says which a person wrote with a matter for us, and adverts and lists stay where they are. What comes in from
there says so on the request, never leaves alone, and its sender counts as unproved. Nothing in the folder is moved or deleted.

**S-112 A price is changed where one sees that it is wrong.** The old price stands in the answer that waits. A press on it, or the
new price typed over it, asks for the new one right there and shows each place that tells the old one (S-108). One yes changes the
topics and every waiting answer that still reads as the agent wrote it, one undo brings all of it back. An answer somebody worked
on is left as it is, and so is one where the old price also stands for something else.

**S-113 Question and address go into one field.** On the page for customers the one field asks for both. When an address stands
in the text, a line says where the answer goes and lets them change it, and nothing else is asked. With two addresses in it, or
none, the field for it comes as before. Whoever has the link reads the address and number a customer wrote only in part.

**S-114 Today answers in the order people ask.** Do I have to do something? The headline, a line on who waits longest and what we
said we would do, and the cards. I came for something: a call, a message, days we are closed, each one press away. What went on?
What was answered alone and what it learned. Is all well? The numbers of the week, last. Nothing is said twice.

**S-115 The next one is not asked about again.** *Extended by S-117.* Somebody answers by hand what stood in no topic. Whoever asks the same a moment
later waits until the agent has learned it and gets a draft: three minutes at most, never where it burns, and no other question
waits for it. What it learns from such an answer it keeps in doubt, too, since a person reads every answer it goes into. The tone
a company has for its customers holds for them alone; what only colleagues read says du.

**S-116 The words say the language, not the model.** A model takes a short German question for English now and then, and then the
whole answer, its subject and its closing words go out in the wrong one. So the code counts the words that show a language, in the
newest message first. Where they show nothing ("Lastenrad Long John"), it is what they wrote before, the language they read our page
in, else the company's. The model is asked only for languages whose words we do not know, and for a call, which a colleague wrote
down. The same goes for what leaves before anyone read the question: that it arrived.

**S-117 A question that waits is looked at again.** *Extended by S-121.* Extends S-115. A colleague's answer to us counts like one to a customer: whoever asks the
same meanwhile waits until it is learned. That holds where the topic has a text already, too, but only once the agent would
ask; what it can answer never waits. And when a topic says something new, whoever wrote it, the agent goes over the questions to colleagues
that are about that and still lie there: with an answer in the topic, a draft takes the question's place. A task stays, since a text
does not do it.

**S-118 What one reads before a yes is on the screen.** Extends S-61. "Read on" was a press for nothing: on a small laptop (1280 by 800)
each answer of the example shop asked for it. Now what people come for beside what waits stands on the line of the greeting,
"on this topic I still ask you every time" stands below the answer, since nobody has to know that before reading it, and the day's sum
no longer comes between while one works. Where an answer is still too long, the page moves up by just what it lacks, when it opens and
from one card to the next, never further than the card's own beginning. Only an answer longer than that has "Read on", which
stays the wall it was: the end has to have been on the screen. Signature and link are the same each time and need no look. On a phone
the yes stands below the answer, so one has read it on the way.

**S-119 By hand it takes one sentence.** What nobody had built for took too long by hand: a call was seven fields, a message three,
days we are closed a sentence and its two dates once more. Five rules now hold on every page. *One sentence fills the form:* the
sentence comes first, code reads it while one types, and what it says stands in the fields below with the words it comes from. The
model is asked only for what is left over, nothing is guessed without saying so, and what somebody set by hand stays. *One changes a
thing where it stands,* with the word for it beside it: a name and a number could not be changed at all once they were in. *A yes
says what happens next* before it is pressed: who calls back and when, that a letter leaves only later, what goes when two topics
become one. *A number names its time.* *Nothing moves while one types:* what appears on the way has its place from the start or
stands below, and what is written down in the settings is kept on leaving the field, without a button that comes and pushes the next field
away.

**S-120 What nobody said is not noted as said.** In the talk the agent takes down a call, a message, a fact or a customer's number. A
name, a number, an address in it has to stand in what it was told or read, the rest has to follow from it. The code holds it against
that (`Said` and `Retold` of an operation): the first time the agent hears that nobody said it, and where it stays with it, the talk
shows it as assumed. A wrong number to call is found only by the customer who waits.

**S-121 A word that waits for its yes helps the next one already.** Extends S-117. What a colleague says about a topic somebody confirmed
changes it only with a yes (S-107). Until then whoever asks the same, before or after, gets a draft from it all the same: the agent
reads the topic with that word in it, as something nobody has confirmed yet, and the card says so beside each number that rests on it.
Such a draft never leaves by itself, not even on a topic the agent answers alone, and where the yes becomes a no, its numbers stand
nowhere again.

**S-122 What colleagues read is in their language.** Extends S-116. A customer writes German, the topics are German, and the people here read
English: then a model asks them in German now and then. So the code looks at the words of each question, task and remark for the people
here, and has the agent say it again once. What it hands in again all the same they get, since nobody waits for a language.

**S-123 A draft is read once more, too.** Extends S-120. Numbers, days and prices are looked up in every answer; what is said in words was read
again only where an answer leaves by itself. But whoever releases a draft trusts what is not marked. So every answer of the agent gets the
second look, knowing what its writer knew: does each sentence follow from a topic, from the conversation, from what a colleague said? That two
matters belong together, or that we repaired something before, holds only where somebody wrote it. The agent hears once what nobody said and
takes it out; what it leaves in is marked, like a number that stands nowhere. An answer from which it took something out does not leave by
itself: somebody looks at it, and reads what it was. This costs one more look of the model at each draft.
A greeting is no claim: to greet somebody by the name they gave, or by the one we have for them, is never marked. By another's name it is.

**S-124 A number is not a person** (S-125 says it for all that is given)**.** A family or an office shares one. Whoever calls from a number we know under another name is somebody else and
gets a record of their own; Frau Weber may be Sabine Weber, but Herr Weber is not Frau Weber. Where two on it could be meant, or nobody gave a
name, it is neither: better a record too many than one person's words in another's. A mail address stays one person's: a call noted with it goes
to them, the form says whose it is, and the name that was given stands beside the call. Who is deleted takes nobody along who only shares their
number, and everything a colleague had given to them, under whatever name it came.

**S-125 One rule says whose a call is** (`whose.go`, for the forms, the agent, assistants, mail and the page alike). A wrong contact may send an answer
to a stranger, one too many costs a click; so what somebody gave has to be theirs, and what is not is never overlooked.

| Address given | Number given | Name | It is |
|---|---|---|---|
| theirs | any | any | them; under another name the form says whose address it is |
| another | any | fits | asked: "known already, but with another address". Until somebody says yes, a contact of its own |
| another | any | another, or none | somebody new |
| none | theirs | fits | them |
| none | theirs | none | them, and it says so; where several share the number, somebody new |
| none | another | fits | asked, as with an address |
| none | we have none | fits | them, and it says so: the number is new |
| none | none | the whole name | them; by the last name alone, them, and it says so |
| none | any | another | somebody new |

A name fits when one is part of the other and Herr is not Frau; a first name alone says nothing. Where two could be meant, it is neither. Whom a
person named or picked is them; whom the agent named is looked at by the same rule, unless a colleague said that it is the same person (`same`).
What stands on the page or in a form anyone may have typed, so there only the address or a number nobody has with an address counts. The number
they called from stays with the request, also when two contacts or two requests become one; they are called back there, and from then on it is
theirs, too. A yes that it is them never sends answers to an address unasked: the form says which one holds from then on, and everyone else puts it
in first (`changeAddress`). `recognizeCustomer` says the rule to everyone who asks.

**S-126 A weekday said on that very day is the next one.** Whoever notes on a Tuesday "he brings it round on Tuesday" means the coming one: for today people
say "today". It was read as today, so the request counted as settled and never came back, and an answer that promised it had no reminder. The same
holds for "Tuesday evening" in one German word on any day. It applies to what is still to come (a note after a call, who calls back when, a promise in an
answer); in a notice for customers "on Tuesday" may be today.

**S-127 "Next week" is a day, too.** "He brings it round next week", "in three days", "mid-January", "in two weeks": what was noted like that had no day, so
after seven days without a word the request was closed, and he had not come yet. Now it comes back on the first of the days somebody named, as it does
with "on Tuesday or Thursday". A promise in an answer and who calls back when read the same words. How it always goes ("as a rule we deliver in three
days") is no promise. What names no day at all is read as the first on which it may be: "in the next few days" and "in a few days" are three days, "in 2
or 3 days" are two, working days pass over a weekend, and "at the weekend" is Saturday.

**S-128 What a person decided stays, whatever a model does later.** Nobody waits for a model: while it thinks, someone answers the request by hand or
closes it. When the model then failed, the request came back to the desk as if nobody had answered; when it took it for no request at all, it was set
aside, and what is set aside goes for good after 30 days. Now it looks once more at the end, in the same breath as it writes: only a request that is
still open is handed over, set aside, closed or joined with another.
The same holds for a topic. Whoever answers by hand often writes down right after it what customers may know, and just then the agent learns from that
answer: its sentence replaced theirs, and nobody had confirmed it any more. Now it reads what they wrote first, and thinks again.

**S-129 A message to many goes to whom its card shows, all at once.** Whoever took one back, answered one of the seven themselves and then wrote to the
others sent that one a second mail: the card showed six, the yes went to seven. Now one rule says whom it is for, on the card and at the yes. It leaves in
one go, so nobody sees half of it on the page, and what breaks off has reached nobody. Who cannot get it is named with the reason; where nobody can, the card
stays and says why.

## What people see

| Page | Answers | Picture |
|---|---|---|
| Today | What needs me? What did I come for? What did it do? | One decision at a time, what one can begin, then the day as light |
| Requests | Is anyone waiting? | Everyone who waits on one line of time, the longest at the end |
| A request | What do they want, what do we say? | The conversation, the answer with its facts traced, the customer beside it |
| Topics | What does it know, what may it do? | First what wants a yes, then what it does alone and what it shows first, by how often it comes up |
| Settings | Where do customers write, how do we sound? | |
| For customers (public) | Can you help me? | A question, the answer while they type, or who has it and by when |

One line on every page takes anything in plain words: "Tell everyone who wrote about the outage that it
is fixed", "Mrs Lehmann called, she wants to move Thursday to Friday".

## What it takes from the platform

Sign-in, the model, mail server and shared mailbox, backups, updates, the company's knowledge (it
writes solved requests there), other apps' tools as the person who is looking (people and deals from
the CRM, quotes and invoices from the ERP). It builds none of that itself.

## What it leaves out

Queues, macros, SLA policies, ticket fields, triggers, roles inside the app: whoever may open the app
sees everything in it. They exist elsewhere to steer people by hand.
