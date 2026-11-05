-- 000226: the months that were closed, and the lines each close froze.
--
-- A month that is not closed is not stored at all: its settlement is computed from the assignments, the postings and
-- the rate card every time it is asked for, so a corrected assignment shows up in the draft immediately. Closing a
-- month writes down what was computed that day - the level and the rate included - and from then on the month is
-- read from these rows. Nothing here is ever updated or deleted by the application; a mistake in a closed month is
-- corrected by the next close, which writes an adjustment line that names the month it adjusts.
--
-- settlement_periods holds one row per closed month. status keeps the design's two states; today a row only ever
-- exists once the month is closed, because a draft is not a record of anything.

CREATE TABLE settlement_periods (
    month     DATE        PRIMARY KEY,
    status    VARCHAR(10) NOT NULL DEFAULT 'closed',
    closed_by VARCHAR(100) NOT NULL DEFAULT '',
    closed_at TIMESTAMP    NOT NULL DEFAULT NOW(),
    CONSTRAINT settlement_periods_status CHECK (status IN ('draft', 'closed')),
    -- a period is a whole month: one row per month, on its first day
    CONSTRAINT settlement_periods_first_of_month CHECK (EXTRACT(DAY FROM month) = 1)
);

COMMENT ON TABLE settlement_periods IS '已关账月份；草稿不落库，关账后才有一行';
COMMENT ON COLUMN settlement_periods.closed_by IS 'users.id，关账人';

CREATE TABLE settlement_lines (
    id            SERIAL PRIMARY KEY,
    month         DATE        NOT NULL,
    kind          VARCHAR(10) NOT NULL,
    adjusts_month DATE,
    employee_id   INTEGER     NOT NULL REFERENCES employees(id),
    project_id    INTEGER     NOT NULL REFERENCES projects(id),
    supply_bu_id  INTEGER     NOT NULL REFERENCES departments(id),
    demand_bu_id  INTEGER     NOT NULL REFERENCES departments(id),
    base_level    VARCHAR(20) NOT NULL,
    manmonths     NUMERIC(6,3)  NOT NULL,
    rate          NUMERIC(12,2) NOT NULL,
    amount        NUMERIC(14,2) NOT NULL,
    created_at    TIMESTAMP   NOT NULL DEFAULT NOW(),
    CONSTRAINT settlement_lines_kind CHECK (kind IN ('regular', 'adjustment')),
    -- a regular line belongs to its own month; an adjustment names the closed month it corrects
    CONSTRAINT settlement_lines_adjusts CHECK ((kind = 'adjustment') = (adjusts_month IS NOT NULL)),
    CONSTRAINT settlement_lines_adjusts_earlier CHECK (adjusts_month IS NULL OR adjusts_month < month),
    CONSTRAINT settlement_lines_first_of_month CHECK (EXTRACT(DAY FROM month) = 1),
    CONSTRAINT settlement_lines_adjusts_first CHECK (adjusts_month IS NULL OR EXTRACT(DAY FROM adjusts_month) = 1),
    CONSTRAINT settlement_lines_regular_positive CHECK (kind <> 'regular' OR manmonths > 0),
    -- a zero adjustment says nothing and would make the next comparison read the same difference twice
    CONSTRAINT settlement_lines_adjustment_nonzero CHECK (kind <> 'adjustment' OR manmonths <> 0)
);

-- One line per (month, kind, adjusted month, person, project, supply BU, demand BU): a closing run that is repeated -
-- two closers, a retried request - cannot write the same difference twice. adjusts_month is NULL for regular lines,
-- and NULLs are distinct in a unique constraint, so it is folded into a value no month can have.
CREATE UNIQUE INDEX idx_settlement_lines_key ON settlement_lines (
    month, kind, COALESCE(adjusts_month, DATE '0001-01-01'), employee_id, project_id, supply_bu_id, demand_bu_id
);

-- The close recomputes every closed month before it, asking for the month's own lines and every adjustment that
-- names it.
CREATE INDEX idx_settlement_lines_month ON settlement_lines (month);
CREATE INDEX idx_settlement_lines_adjusts ON settlement_lines (adjusts_month) WHERE adjusts_month IS NOT NULL;
-- A BU leader reads the pairs their BU is one side of.
CREATE INDEX idx_settlement_lines_bu ON settlement_lines (supply_bu_id, demand_bu_id);

COMMENT ON TABLE settlement_lines IS '关账时固化的结算明细，只增不改；调整行 adjusts_month 记录被调整的月份';
COMMENT ON COLUMN settlement_lines.manmonths IS '人月，占比/100 保留三位；调整行可为负';
COMMENT ON COLUMN settlement_lines.rate IS '关账当天的职级月单价，之后调价不影响本行';
COMMENT ON COLUMN settlement_lines.kind IS 'regular=当月明细；adjustment=对某个已关账月份的差额';
