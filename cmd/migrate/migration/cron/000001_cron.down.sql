DROP TABLE IF EXISTS "__PREFIX__crontab_logs";
DROP TABLE IF EXISTS "__PREFIX__crontabs";

DELETE FROM "__PREFIX__admin_rules" WHERE "id" IN (37, 38, 39, 40, 41, 42, 43);
