CREATE TABLE settlement_context_corrections (
 id bigserial PRIMARY KEY,
 month date NOT NULL REFERENCES settlement_periods(month),
 reason text NOT NULL CHECK(length(btrim(reason)) > 0),
 actor text NOT NULL,
 previous_projects jsonb,
 previous_departments jsonb,
 created_at timestamptz NOT NULL DEFAULT now()
);
