-- Someone outside knows it: the parcel service, a supplier. dir of a message: asked (our question to
-- them), told (what they wrote back); who is the one asked, or who wrote.
ALTER TABLE message ADD COLUMN who TEXT NOT NULL DEFAULT '';
-- Whom a request waits for beside the customer, by name; empty: nobody.
ALTER TABLE request ADD COLUMN asks TEXT NOT NULL DEFAULT '';
CREATE INDEX message_asked ON message(at) WHERE dir='asked';
