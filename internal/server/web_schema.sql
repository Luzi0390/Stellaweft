CREATE TABLE web_codes (
 digest BLOB PRIMARY KEY, credential INTEGER NOT NULL REFERENCES credentials,
 expires INTEGER NOT NULL, origin TEXT NOT NULL
);
CREATE INDEX web_code_expiry ON web_codes(expires);
CREATE TABLE web_sessions (
 id INTEGER PRIMARY KEY AUTOINCREMENT, digest BLOB NOT NULL UNIQUE,
 credential INTEGER NOT NULL REFERENCES credentials, origin TEXT NOT NULL,
 browser TEXT NOT NULL, os TEXT NOT NULL,
 created INTEGER NOT NULL, active INTEGER NOT NULL, expires INTEGER NOT NULL
);
CREATE INDEX web_session_expiry ON web_sessions(expires);
CREATE INDEX web_session_device ON web_sessions(credential);
CREATE TABLE web_favorites (
 project INTEGER NOT NULL REFERENCES projects, record INTEGER NOT NULL REFERENCES records,
 created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(project,record)
);
CREATE TABLE web_reading (
 credential INTEGER NOT NULL REFERENCES credentials, record INTEGER NOT NULL REFERENCES records,
 progress INTEGER NOT NULL DEFAULT 0 CHECK(progress BETWEEN 0 AND 100),
 updated TEXT DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(credential,record)
);
CREATE INDEX web_recent ON web_reading(credential,updated DESC,record DESC) WHERE updated IS NOT NULL;
CREATE TABLE web_bookmarks (
 credential INTEGER NOT NULL REFERENCES credentials, record INTEGER NOT NULL REFERENCES records,
 progress INTEGER NOT NULL CHECK(progress BETWEEN 0 AND 100), PRIMARY KEY(credential,record,progress)
);
CREATE TABLE web_seen (
 credential INTEGER NOT NULL REFERENCES credentials, record INTEGER NOT NULL REFERENCES records,
 reply INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(credential,record,reply)
);
CREATE INDEX replies_record ON replies(record,id);

CREATE TRIGGER web_revoke AFTER UPDATE OF revoked ON credentials WHEN new.revoked=1 BEGIN
 DELETE FROM web_sessions WHERE credential=new.id;
 DELETE FROM web_codes WHERE credential=new.id;
END;
CREATE TRIGGER web_leave AFTER UPDATE OF active ON members WHEN old.active=1 AND new.active=0 BEGIN
 DELETE FROM web_favorites WHERE project=new.project AND record IN (SELECT id FROM records WHERE space=new.space);
 DELETE FROM web_reading WHERE credential IN (SELECT id FROM credentials WHERE project=new.project)
 AND record IN (SELECT id FROM records WHERE space=new.space);
 DELETE FROM web_bookmarks WHERE credential IN (SELECT id FROM credentials WHERE project=new.project)
 AND record IN (SELECT id FROM records WHERE space=new.space);
 DELETE FROM web_seen WHERE credential IN (SELECT id FROM credentials WHERE project=new.project)
 AND record IN (SELECT id FROM records WHERE space=new.space);
END;
PRAGMA user_version = 5;
