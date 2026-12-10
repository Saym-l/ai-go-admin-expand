-- crontabs 增加任务来源列，区分代码定义任务与后台手动创建任务
ALTER TABLE "__PREFIX__crontabs" ADD COLUMN IF NOT EXISTS "source" varchar(16) NOT NULL DEFAULT 'manual';
COMMENT ON COLUMN "__PREFIX__crontabs"."source" IS '任务来源:code=代码定义,manual=后台创建';
