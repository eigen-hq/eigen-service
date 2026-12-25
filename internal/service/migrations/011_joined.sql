-- Two requests about the same matter are one: the number of the one it went into.
ALTER TABLE request ADD COLUMN joined INTEGER NOT NULL DEFAULT 0;
-- The other open one it seems to belong to, as the agent read it.
ALTER TABLE request ADD COLUMN maybe INTEGER NOT NULL DEFAULT 0;
-- The request a message came to, before that one was joined to this.
ALTER TABLE message ADD COLUMN came INTEGER NOT NULL DEFAULT 0;
CREATE INDEX request_joined ON request(joined) WHERE joined<>0;
