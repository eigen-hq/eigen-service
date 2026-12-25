-- What Today, the topics and the list of requests ask for, found without reading everything there is.
CREATE INDEX message_at ON message(dir, at, author, state);
CREATE INDEX message_leaving ON message(send_at) WHERE state = 'leaving';
CREATE INDEX message_seen ON message(topic, seen_at) WHERE seen <> 0;
DROP INDEX message_topic;
CREATE INDEX message_topic ON message(topic, dir, at);
CREATE INDEX request_at ON request(at, state, topic);
CREATE INDEX request_last ON request(last_at);
CREATE INDEX request_answered ON request(answered_at, at);
CREATE INDEX request_waits ON request(waits_since) WHERE waits_since <> '';
