CREATE VIRTUAL TABLE chat_search USING fts5(body, content='', tokenize='unicode61 remove_diacritics 2');

CREATE TRIGGER chat_search_events AFTER INSERT ON events WHEN new.type IN ('run.message', 'room.said') BEGIN
    INSERT INTO chat_search(rowid, body) VALUES (new.seq, json_extract(new.payload, '$.text'));
END;

INSERT INTO chat_search(rowid, body)
SELECT seq, json_extract(payload, '$.text') FROM events WHERE type IN ('run.message', 'room.said');
