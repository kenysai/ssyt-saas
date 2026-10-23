-- Only the Chinese versions can go back: a (period, day, version) of the old key is one version, so the English ones are dropped.
DELETE FROM recruit_report_insight_locks WHERE lang <> 'zh';
ALTER TABLE recruit_report_insight_locks DROP CONSTRAINT recruit_report_insight_locks_pkey;
ALTER TABLE recruit_report_insight_locks DROP COLUMN lang;
ALTER TABLE recruit_report_insight_locks ADD PRIMARY KEY (period, start_date, end_date);

DELETE FROM recruit_report_insights WHERE lang <> 'zh';
DROP INDEX idx_recruit_report_insights_lookup;
ALTER TABLE recruit_report_insights DROP CONSTRAINT recruit_report_insights_period_start_end_lang_version_key;
ALTER TABLE recruit_report_insights DROP CONSTRAINT recruit_report_insights_period_start_end_lang_current_key;
ALTER TABLE recruit_report_insights DROP COLUMN lang;
ALTER TABLE recruit_report_insights ADD CONSTRAINT recruit_report_insights_period_start_date_end_date_version_key UNIQUE (period, start_date, end_date, version);
ALTER TABLE recruit_report_insights ADD CONSTRAINT recruit_report_insights_period_start_date_end_date_current__key UNIQUE (period, start_date, end_date, current_slot);
CREATE INDEX idx_recruit_report_insights_lookup ON recruit_report_insights (period, start_date, end_date, context_hash, config_hash);
