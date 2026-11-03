-- The people control sheet names iOS and Android roles; the dictionary did not carry them.
INSERT INTO tech_stack_configs (name, sort_order)
SELECT v.name, v.sort_order
FROM (VALUES ('iOS', 15), ('Android', 16)) AS v(name, sort_order)
WHERE NOT EXISTS (SELECT 1 FROM tech_stack_configs c WHERE lower(c.name) = lower(v.name));
