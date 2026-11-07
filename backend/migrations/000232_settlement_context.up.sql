-- Freeze organization context when closing. Existing periods have no trustworthy historical tree;
-- preserve their recorded charges, and require review before assigning new historical pairs.
CREATE TABLE settlement_context (
 month date PRIMARY KEY REFERENCES settlement_periods(month),
 projects jsonb NOT NULL,
 departments jsonb NOT NULL
);
