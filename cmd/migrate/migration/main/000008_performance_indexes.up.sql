-- 高频查询补充索引
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_attachments_driver_url" ON "__PREFIX__attachments" ("driver", "url");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_configs_group" ON "__PREFIX__configs" ("group");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_admin_groups_pid" ON "__PREFIX__admin_groups" ("pid");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_admin_logs_created_at" ON "__PREFIX__admin_logs" ("created_at");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_tokens_type_expired_at" ON "__PREFIX__tokens" ("type", "expired_at");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_tokens_user_type" ON "__PREFIX__tokens" ("user_id", "type");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_login_logs_admin_id" ON "__PREFIX__login_logs" ("admin_id");
