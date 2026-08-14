-- 007_imap.sql:IMAP 文件夹注册与 UIDVALIDITY
-- imap_state 兼作 IMAP 文件夹清单(INBOX 与内置文件夹 sent/trash/drafts 无需注册,
-- 仅 IMAP CREATE 创建的自定义文件夹在此登记),并持久化各文件夹的 UIDVALIDITY。

CREATE TABLE IF NOT EXISTS imap_state (
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder       TEXT   NOT NULL,               -- 小写文件夹名,如 inbox / sent / 自定义名
    uid_validity BIGINT NOT NULL,
    PRIMARY KEY (user_id, folder)
);
