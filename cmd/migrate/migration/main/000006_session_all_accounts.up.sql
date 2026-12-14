-- 「在线会话」升级为全账号会话管理：原「下线其他会话」（自助语义）节点替换为「下线账号会话」（管理语义）
UPDATE "__PREFIX__admin_rules"
SET "title" = '下线账号会话', "name" = 'routine/session/delete-user', "updated_at" = NOW()
WHERE "id" = 49 AND "name" = 'routine/session/delete-others';
