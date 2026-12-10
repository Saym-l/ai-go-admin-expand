-- 「开发管理」（id=44）下新增「队列监控」菜单：iframe 方式内嵌 asynqmon 监控页
-- url 为同源后端挂载路径，鉴权经 cookie 中转（未登录时引导页自动从 localStorage 写入）
INSERT INTO "__PREFIX__admin_rules" ("id", "pid", "type", "title", "name", "path", "icon", "open_type", "url", "component", "keepalive", "extend", "remark", "weigh", "status", "updated_at", "created_at") VALUES
    (45, 44, 'menu', '队列监控', 'queue-mon', 'queue/mon', 'lucide-list-todo', 'iframe', '/admin/queue/mon/', '', 1, '', '', 99, 1, NOW(), NOW())
ON CONFLICT DO NOTHING;

-- 显式插入的 ID 不会推进自增序列，需重新校准，避免后续界面新增规则撞键
SELECT setval(pg_get_serial_sequence('"__PREFIX__admin_rules"', 'id'), (SELECT COALESCE(MAX("id"), 1) FROM "__PREFIX__admin_rules"));
