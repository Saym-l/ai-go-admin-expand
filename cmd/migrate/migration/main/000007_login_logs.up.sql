-- 登录日志表 + 「登录日志」菜单（常规管理下）与权限节点
CREATE TABLE IF NOT EXISTS "__PREFIX__login_logs" (
    "id"         bigserial PRIMARY KEY,
    "username"   varchar(64) NOT NULL DEFAULT '',
    "admin_id"   bigint NOT NULL DEFAULT 0,
    "ip"         varchar(64) NOT NULL DEFAULT '',
    "user_agent" varchar(255) NOT NULL DEFAULT '',
    "browser"    varchar(64) NOT NULL DEFAULT '',
    "os"         varchar(64) NOT NULL DEFAULT '',
    "device"     varchar(16) NOT NULL DEFAULT 'unknown',
    "status"     varchar(16) NOT NULL DEFAULT 'fail',
    "message"    varchar(255) NOT NULL DEFAULT '',
    "created_at" timestamptz
);
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_login_logs_username" ON "__PREFIX__login_logs" ("username");
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_login_logs_created_at" ON "__PREFIX__login_logs" ("created_at");
COMMENT ON TABLE "__PREFIX__login_logs" IS '登录日志';
COMMENT ON COLUMN "__PREFIX__login_logs"."username" IS '登录用户名';
COMMENT ON COLUMN "__PREFIX__login_logs"."admin_id" IS '管理员ID（失败且无此账号时为0）';
COMMENT ON COLUMN "__PREFIX__login_logs"."ip" IS '登录IP';
COMMENT ON COLUMN "__PREFIX__login_logs"."user_agent" IS 'User-Agent';
COMMENT ON COLUMN "__PREFIX__login_logs"."browser" IS '浏览器（含版本）';
COMMENT ON COLUMN "__PREFIX__login_logs"."os" IS '操作系统（含版本）';
COMMENT ON COLUMN "__PREFIX__login_logs"."device" IS '设备类型:desktop/mobile/tablet/bot/unknown';
COMMENT ON COLUMN "__PREFIX__login_logs"."status" IS '状态:success=成功,fail=失败';
COMMENT ON COLUMN "__PREFIX__login_logs"."message" IS '结果说明（失败原因）';
COMMENT ON COLUMN "__PREFIX__login_logs"."created_at" IS '创建时间';

INSERT INTO "__PREFIX__admin_rules" ("id", "pid", "type", "title", "name", "path", "icon", "open_type", "url", "component", "keepalive", "extend", "remark", "weigh", "status", "updated_at", "created_at") VALUES
    (50, 22, 'menu', '登录日志', 'routine/loginLog', 'routine/loginLog', 'lucide-scroll-text', 'tab', '', '/src/views/admin/routine/loginLog/index.vue', 1, '', '', 94, 1, NOW(), NOW()),
    (51, 50, 'node', '查看', 'routine/loginLog/read', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW()),
    (52, 50, 'node', '删除', 'routine/loginLog/delete', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW())
ON CONFLICT DO NOTHING;

SELECT setval(pg_get_serial_sequence('"__PREFIX__admin_rules"', 'id'), (SELECT COALESCE(MAX("id"), 1) FROM "__PREFIX__admin_rules"));
