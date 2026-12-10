
-- memo_version
CREATE TABLE `memo_version` (
  `id`         INT    NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `memo_id`    INT    NOT NULL,
  `creator_id` INT    NOT NULL,
  `content`    TEXT   NOT NULL,
  `created_ts` BIGINT NOT NULL DEFAULT (UNIX_TIMESTAMP()),
  FOREIGN KEY (`memo_id`) REFERENCES `memo`(`id`) ON DELETE CASCADE
);

CREATE INDEX `idx_memo_version_memo_created`
  ON `memo_version`(`memo_id`, `created_ts` DESC, `id` DESC);
