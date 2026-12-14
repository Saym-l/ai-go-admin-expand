-- 定时任务挪回「常规管理」（id=22），并在无其他子菜单（如队列监控）时删除「开发管理」目录（id=44）
UPDATE "__PREFIX__admin_rules" SET "pid" = 22 WHERE "id" = 37;

DELETE FROM "__PREFIX__admin_rules"
WHERE "id" = 44
  AND NOT EXISTS (SELECT 1 FROM "__PREFIX__admin_rules" WHERE "pid" = 44);
