-- 定时任务挪回「常规管理」（id=22），并删除「开发管理」目录（id=44）
UPDATE "__PREFIX__admin_rules" SET "pid" = 22 WHERE "id" = 37;

DELETE FROM "__PREFIX__admin_rules" WHERE "id" = 44;
