-- 000240: a workplace's 地 becomes a code of the dictionary (000236): which province and city it sits in, next to the
-- detailed address it already had. A workplace keeps only one row (there is no hand-typed city channel to be
-- exclusive with), and unlike an employee's or a candidate's 地 the code may name a province or the city under it --
-- a whole region (北京, 香港) is an answer of its own.
--
-- No backfill: `address` is a detailed address somebody typed ("苏州市工业园区…"), and cutting a province and a city
-- out of it is a parsing job this migration does not do. Who fills the code is the workplace form, going forward.
--
-- The down migration drops the column.

ALTER TABLE workplaces ADD COLUMN district_code VARCHAR(6) REFERENCES districts(code);
