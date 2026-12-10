-- 新建「开发管理」菜单目录，并将定时任务（id=37）从「常规管理」（id=22）挪入
-- 仅变更菜单树层级归属（pid）：菜单 name/path、权限节点、前后端路由均不受影响
INSERT INTO "__PREFIX__admin_rules" ("id", "pid", "type", "title", "name", "path", "icon", "open_type", "url", "component", "keepalive", "extend", "remark", "weigh", "status", "updated_at", "created_at") VALUES
    (44, NULL, 'dir', '开发管理', 'dev', 'dev', 'lucide-terminal', '', '', '', 1, '', '', 995, 1, NOW(), NOW())
ON CONFLICT DO NOTHING;

UPDATE "__PREFIX__admin_rules" SET "pid" = 44 WHERE "id" = 37;

-- 显式插入的 ID 不会推进自增序列，需重新校准，避免后续界面新增规则撞键
SELECT setval(pg_get_serial_sequence('"__PREFIX__admin_rules"', 'id'), (SELECT COALESCE(MAX("id"), 1) FROM "__PREFIX__admin_rules"));
