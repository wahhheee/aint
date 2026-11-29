-- 稿件目录和试玩记录仅在实际创作时登记，跟随作品或存档删除。
CREATE TABLE IF NOT EXISTS work_drafts (
  work_id TEXT PRIMARY KEY REFERENCES works(id) ON DELETE CASCADE,
  path TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS trial_saves (
  save_id TEXT PRIMARY KEY REFERENCES saves(id) ON DELETE CASCADE,
  tree_hash TEXT NOT NULL
);

-- 每部作品有一份可更新的试玩内容，固定版本继续按文件树哈希去重。
DROP INDEX IF EXISTS idx_work_versions_hash;
CREATE UNIQUE INDEX IF NOT EXISTS idx_work_versions_fixed_hash ON work_versions(work_id, tree_hash)
  WHERE is_dev = 0 AND json_extract(source, '$.type') <> 'preview';
CREATE UNIQUE INDEX IF NOT EXISTS idx_work_versions_preview ON work_versions(work_id)
  WHERE json_extract(source, '$.type') = 'preview';
