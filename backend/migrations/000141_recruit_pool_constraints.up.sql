-- 000141: the talent pool's data rules as database guarantees, and an index for the pool statistics.
--
-- A candidate in the pipeline carries no reserve fields (leaving the pool clears them in the same statement; this
-- makes it a guarantee), and the tags are an array of at most 20 (the limit of ToPool and of the pool edit).
UPDATE candidates SET reserve_tags = '[]' WHERE jsonb_typeof(reserve_tags) <> 'array';
UPDATE candidates c SET reserve_tags = (
        SELECT COALESCE(jsonb_agg(t.v ORDER BY t.o), '[]'::jsonb)
        FROM jsonb_array_elements(c.reserve_tags) WITH ORDINALITY AS t(v, o) WHERE t.o <= 20)
WHERE jsonb_array_length(c.reserve_tags) > 20;
UPDATE candidates SET reserve_reason = NULL, reserve_direction = NULL, reserve_note = NULL,
       reserve_tags = '[]', reserved_by_user_id = NULL
WHERE candidate_scope = 'pipeline' AND (reserve_reason IS NOT NULL OR reserve_direction IS NOT NULL
      OR reserve_note IS NOT NULL OR reserve_tags <> '[]'::jsonb OR reserved_by_user_id IS NOT NULL);
ALTER TABLE candidates
    ADD CONSTRAINT chk_candidates_reserve_tags CHECK (jsonb_typeof(reserve_tags) = 'array' AND jsonb_array_length(reserve_tags) <= 20),
    ADD CONSTRAINT chk_candidates_reserve_only_pool CHECK (candidate_scope = 'pool' OR
        (reserve_reason IS NULL AND reserve_direction IS NULL AND reserve_note IS NULL
         AND reserve_tags = '[]'::jsonb AND reserved_by_user_id IS NULL));
-- "taken to a vacancy this month" counts the activation events
CREATE INDEX idx_timeline_pool_activated ON candidate_timeline_events (created_at) WHERE event_type = '从储备库激活到岗位';
