-- tokens 增加登录会话元数据列，服务于在线会话管理（登录设备列表/踢除）
ALTER TABLE "__PREFIX__tokens" ADD COLUMN IF NOT EXISTS "ip" varchar(64) NOT NULL DEFAULT '';
ALTER TABLE "__PREFIX__tokens" ADD COLUMN IF NOT EXISTS "user_agent" varchar(255) NOT NULL DEFAULT '';
COMMENT ON COLUMN "__PREFIX__tokens"."ip" IS '登录IP';
COMMENT ON COLUMN "__PREFIX__tokens"."user_agent" IS '登录User-Agent';
