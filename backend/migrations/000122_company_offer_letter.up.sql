-- 000122: the sentences of the offer letter that are the issuing company's own (bank of the payroll card, how the
-- trial / internship period works, how many days the offer is valid, which documents to bring). Nothing is written
-- for any company: a clause that is empty is left out of the letter (or shown as "请咨询 HR"). They are copied into
-- the offer's company_snapshot when the offer is sent, so a later edit does not change a letter already sent.
ALTER TABLE companies
    ADD COLUMN offer_payroll_bank      VARCHAR(64)   NOT NULL DEFAULT '',
    ADD COLUMN offer_internship_clause VARCHAR(500)  NOT NULL DEFAULT '',
    ADD COLUMN offer_valid_days        INTEGER,
    ADD COLUMN offer_documents         VARCHAR(2000) NOT NULL DEFAULT '',
    ADD CONSTRAINT chk_companies_offer_valid_days CHECK (offer_valid_days IS NULL OR offer_valid_days BETWEEN 1 AND 90);
