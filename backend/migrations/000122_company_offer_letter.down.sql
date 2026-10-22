ALTER TABLE companies
    DROP CONSTRAINT chk_companies_offer_valid_days,
    DROP COLUMN offer_documents,
    DROP COLUMN offer_valid_days,
    DROP COLUMN offer_internship_clause,
    DROP COLUMN offer_payroll_bank;
