-- 000057: workplaces are listed in pinyin order by a key the application computes (internal/pkg/pinyinsort): the ICU
-- collation read common polyphonic place names wrongly (厦门 as sha men, 长沙 as zhang sha) and put Latin names after
-- every Chinese one. SQL cannot compute the key, so existing rows start with '' and the backend fills in the key of
-- every live workplace whose stored key differs from the computed one when it starts (workplace.RefreshSortKeys);
-- creating or renaming a workplace stores its key.
ALTER TABLE workplaces ADD COLUMN sort_key TEXT NOT NULL DEFAULT '';
