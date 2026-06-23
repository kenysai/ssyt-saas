-- Create position_configs table
CREATE TABLE position_configs (
  id SERIAL PRIMARY KEY,
  name VARCHAR(100) NOT NULL UNIQUE,       -- 岗位名称，如"产品经理"
  category VARCHAR(50) DEFAULT 'general',  -- 分类：tech/management/operation/general
  sort_order INTEGER DEFAULT 0,            -- 排序权重
  is_active BOOLEAN DEFAULT TRUE,          -- 是否启用
  created_at TIMESTAMP DEFAULT NOW(),
  updated_at TIMESTAMP DEFAULT NOW(),
  deleted_at TIMESTAMP                    -- 软删除
);

-- 创建索引
CREATE INDEX idx_position_configs_active ON position_configs(is_active) WHERE deleted_at IS NULL;
CREATE INDEX idx_position_configs_category ON position_configs(category) WHERE deleted_at IS NULL;

-- 插入默认岗位数据
INSERT INTO position_configs (name, category, sort_order) VALUES
  ('产品经理', 'management', 1),
  ('软件架构师', 'tech', 2),
  ('开发工程师', 'tech', 3),
  ('测试工程师', 'tech', 4),
  ('运维工程师', 'tech', 5),
  ('项目经理', 'management', 6);