DROP INDEX IF EXISTS "__PREFIX__idx_crontab_logs_crontab_id_id";
CREATE INDEX IF NOT EXISTS "__PREFIX__idx_crontab_logs_crontab_id"
    ON "__PREFIX__crontab_logs" ("crontab_id");
