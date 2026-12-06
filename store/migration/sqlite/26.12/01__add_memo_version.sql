
-- memo_version
CREATE TABLE memo_version (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  memo_id    INTEGER NOT NULL,
  creator_id INTEGER NOT NULL,
  content    TEXT    NOT NULL,
  created_ts BIGINT  NOT NULL DEFAULT (strftime('%s', 'now')),
  FOREIGN KEY (memo_id) REFERENCES memo(id) ON DELETE CASCADE
);

CREATE INDEX idx_memo_version_memo_created
  ON memo_version(memo_id, created_ts DESC, id DESC);
