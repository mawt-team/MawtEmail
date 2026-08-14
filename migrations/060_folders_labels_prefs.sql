-- 060_folders_labels_prefs.sql:文件夹/标签设置页偏好持久化。
-- 支持系统文件夹与自定义文件夹的显示(show)/折叠(collapse)/隐藏(hide)状态,
-- 以及侧栏「超大附件」入口显隐。

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS folder_visibility TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS show_large_attachments BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN user_prefs.folder_visibility IS '文件夹显隐/折叠状态 JSON(如 {"inbox":"show","drafts":"collapse","spam":"hide"});空对象表示全部默认显示';
COMMENT ON COLUMN user_prefs.show_large_attachments IS '是否显示「超大附件」入口:TRUE=显示(默认),FALSE=隐藏';
