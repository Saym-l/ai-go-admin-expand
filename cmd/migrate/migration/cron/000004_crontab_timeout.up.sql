-- crontabs 增加单任务执行超时时间，0 表示继承全局 cron.timeout
ALTER TABLE "__PREFIX__crontabs" ADD COLUMN IF NOT EXISTS "timeout" integer NOT NULL DEFAULT 0;
COMMENT ON COLUMN "__PREFIX__crontabs"."timeout" IS '执行超时时间（秒，0=继承全局默认）';
