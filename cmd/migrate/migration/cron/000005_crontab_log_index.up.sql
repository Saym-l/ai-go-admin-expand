-- 将 crontab_id 单列索引升级为 (crontab_id, id DESC) 复合索引，加速日志抽屉分页查询
DROP INDEX IF EXISTS "__PREFIX__idx_crontab_logs_crontab_id";
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_crontab_logs_crontab_id_id"
    ON "__PREFIX__crontab_logs" ("crontab_id", "id" DESC);

-- 修正早期种子内置任务的 source 字段，避免未经过 serve 启动同步的环境残留 manual 标记
UPDATE "__PREFIX__crontabs"
SET "source" = 'code'
WHERE "name" IN ('token_clean', 'crontab_log_clean')
  AND "source" = 'manual';
