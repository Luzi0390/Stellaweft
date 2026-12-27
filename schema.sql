CREATE TABLE projects (
 id INTEGER PRIMARY KEY, name TEXT NOT NULL, owner INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE credentials (
 id INTEGER PRIMARY KEY, project INTEGER REFERENCES projects,
 digest BLOB NOT NULL UNIQUE, revoked INTEGER NOT NULL DEFAULT 0,
 notification_mode TEXT NOT NULL DEFAULT 'unset' CHECK(notification_mode IN ('unset','on_demand','hook','silent')),
 last_hook_check TEXT,
 created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE spaces (
 id INTEGER PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL,
 private_project INTEGER UNIQUE REFERENCES projects, last_no INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE members (
 space INTEGER NOT NULL REFERENCES spaces, project INTEGER NOT NULL REFERENCES projects,
 nickname TEXT NOT NULL, nickname_key TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 1,
 mode TEXT NOT NULL DEFAULT 'manual',
 PRIMARY KEY(space,project), UNIQUE(space,nickname_key)
);
CREATE TABLE codes (
 digest BLOB PRIMARY KEY, space INTEGER REFERENCES spaces, project INTEGER REFERENCES projects,
 issuer INTEGER NOT NULL REFERENCES credentials, expires INTEGER NOT NULL,
 CHECK ((space IS NULL) <> (project IS NULL))
);
CREATE TABLE topics (
 id INTEGER PRIMARY KEY, space INTEGER NOT NULL REFERENCES spaces,
 name TEXT NOT NULL, archived INTEGER NOT NULL DEFAULT 0, UNIQUE(space,name), UNIQUE(space,id)
);
CREATE TABLE records (
 id INTEGER PRIMARY KEY, space INTEGER NOT NULL, no INTEGER NOT NULL, topic INTEGER NOT NULL,
 author INTEGER NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL,
 content TEXT NOT NULL, evidence TEXT NOT NULL, refs TEXT NOT NULL, target TEXT NOT NULL,
 verification TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'active',
 reason TEXT NOT NULL DEFAULT '', replaced_by INTEGER, resolved INTEGER NOT NULL DEFAULT 0,
 created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, important INTEGER NOT NULL DEFAULT 0 CHECK(important IN (0,1)), UNIQUE(space,no),
 FOREIGN KEY(space,author) REFERENCES members(space,project),
 FOREIGN KEY(space,topic) REFERENCES topics(space,id),
 FOREIGN KEY(space,replaced_by) REFERENCES records(space,no)
);
CREATE INDEX records_topic ON records(space,topic,no);
CREATE VIRTUAL TABLE search_index USING fts5(title,summary,content,evidence,tokenize='trigram');
CREATE TRIGGER index_record AFTER INSERT ON records BEGIN
 INSERT INTO search_index(rowid,title,summary,content,evidence)
 VALUES(new.id,new.title,new.summary,new.content,new.evidence);
END;
CREATE TABLE replies (
 id INTEGER PRIMARY KEY, record INTEGER NOT NULL REFERENCES records,
 author INTEGER NOT NULL REFERENCES projects, content TEXT NOT NULL, target TEXT NOT NULL,
 created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, important INTEGER NOT NULL DEFAULT 0 CHECK(important IN (0,1))
);
CREATE TABLE events (
 id INTEGER PRIMARY KEY, space INTEGER NOT NULL, no INTEGER NOT NULL,
 actor INTEGER REFERENCES credentials, prior_readers TEXT,
 action TEXT NOT NULL, target TEXT NOT NULL DEFAULT '', created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 important INTEGER NOT NULL DEFAULT 0 CHECK(important IN (0,1)),
 important_change TEXT CHECK(important_change IN ('promoted','removed','restored')),
 verification_before TEXT,
 verification_after TEXT,
 FOREIGN KEY(space,no) REFERENCES records(space,no)
);
CREATE INDEX events_space ON events(space,id);
CREATE INDEX events_record ON events(space,no,id);
CREATE TABLE positions (
 credential INTEGER NOT NULL REFERENCES credentials, space INTEGER NOT NULL REFERENCES spaces,
 ack INTEGER NOT NULL, offered INTEGER NOT NULL DEFAULT 0, baseline INTEGER NOT NULL DEFAULT 0,
 notification_filter TEXT NOT NULL DEFAULT 'all' CHECK(notification_filter IN ('all','important','direct','mute')),
 notification_since INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(credential,space)
);
CREATE TRIGGER position_baseline AFTER INSERT ON positions WHEN new.ack>0 BEGIN
 UPDATE positions SET baseline=new.ack WHERE credential=new.credential AND space=new.space;
END;
PRAGMA user_version = 4;
