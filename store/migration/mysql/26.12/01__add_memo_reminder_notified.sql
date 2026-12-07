-- The due time of the last occurrence of each reminder that was notified.
-- memo_reminder_notification
CREATE TABLE IF NOT EXISTS `memo_reminder_notification` (
  `reminder_id` INT    NOT NULL PRIMARY KEY,
  `notified_ts` BIGINT NOT NULL,
  FOREIGN KEY (`reminder_id`) REFERENCES `memo_reminder`(`id`) ON DELETE CASCADE
);
