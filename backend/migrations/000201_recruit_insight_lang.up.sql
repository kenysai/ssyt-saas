-- The AI insight is written in the language of the screen that asks for it: each (period, language) has its own
-- versions, current version and generation lease. Rows made before this are Chinese.
ALTER TABLE recruit_report_insights ADD COLUMN lang VARCHAR(8) NOT NULL DEFAULT 'zh' CHECK (lang IN ('zh', 'en'));
ALTER TABLE recruit_report_insights DROP CONSTRAINT recruit_report_insights_period_start_date_end_date_version_key;
ALTER TABLE recruit_report_insights DROP CONSTRAINT recruit_report_insights_period_start_date_end_date_current__key;
ALTER TABLE recruit_report_insights ADD CONSTRAINT recruit_report_insights_period_start_end_lang_version_key UNIQUE (period, start_date, end_date, lang, version);
ALTER TABLE recruit_report_insights ADD CONSTRAINT recruit_report_insights_period_start_end_lang_current_key UNIQUE (period, start_date, end_date, lang, current_slot);
DROP INDEX idx_recruit_report_insights_lookup;
CREATE INDEX idx_recruit_report_insights_lookup ON recruit_report_insights (period, start_date, end_date, lang, context_hash, config_hash);

ALTER TABLE recruit_report_insight_locks ADD COLUMN lang VARCHAR(8) NOT NULL DEFAULT 'zh';
ALTER TABLE recruit_report_insight_locks DROP CONSTRAINT recruit_report_insight_locks_pkey;
ALTER TABLE recruit_report_insight_locks ADD PRIMARY KEY (period, start_date, end_date, lang);
