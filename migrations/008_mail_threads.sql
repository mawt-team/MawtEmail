-- 008_mail_threads.sql:邮件会话线程支持(References/In-Reply-To 链)。
-- 供会话视图(threading)与回复/转发的 References 头构造使用。

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS in_reply_to TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS "references" TEXT NOT NULL DEFAULT '';
