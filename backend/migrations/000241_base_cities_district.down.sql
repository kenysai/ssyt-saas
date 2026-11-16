-- 000241 down: the preference goes back to a hand-typed name. The codes the link wrote are not recoverable (that is
-- what storing a code instead of a name means), but the rows themselves are: `name` was kept for exactly this.
DROP INDEX idx_base_cities_district_unique;
ALTER TABLE base_cities DROP COLUMN district_code;
