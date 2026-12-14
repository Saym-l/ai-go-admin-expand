UPDATE "__PREFIX__admin_rules"
SET "title" = '下线其他会话', "name" = 'routine/session/delete-others', "updated_at" = NOW()
WHERE "id" = 49 AND "name" = 'routine/session/delete-user';
