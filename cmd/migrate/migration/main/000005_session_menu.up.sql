-- 新建「在线会话」菜单（常规管理下）与权限节点
INSERT INTO "__PREFIX__admin_rules" ("id", "pid", "type", "title", "name", "path", "icon", "open_type", "url", "component", "keepalive", "extend", "remark", "weigh", "status", "updated_at", "created_at") VALUES
    (46, 22, 'menu', '在线会话', 'routine/session', 'routine/session', 'lucide-monitor-smartphone', 'tab', '', '/src/views/admin/routine/session/index.vue', 1, '', '', 96, 1, NOW(), NOW()),
    (47, 46, 'node', '查看', 'routine/session/read', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW()),
    (48, 46, 'node', '下线', 'routine/session/delete', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW()),
    (49, 46, 'node', '下线其他会话', 'routine/session/delete-others', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW())
ON CONFLICT DO NOTHING;

-- 显式插入的 ID 不会推进自增序列，需重新校准，避免后续界面新增规则撞键
SELECT setval(pg_get_serial_sequence('"__PREFIX__admin_rules"', 'id'), (SELECT COALESCE(MAX("id"), 1) FROM "__PREFIX__admin_rules"));
