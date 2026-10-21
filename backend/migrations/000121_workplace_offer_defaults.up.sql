-- 000121: what an offer takes over from a workplace when HR picks one (together with the address): the salary
-- structure and the social insurance / housing fund note of that place. Both are empty until somebody writes them.
ALTER TABLE workplaces
    ADD COLUMN offer_salary_structure      VARCHAR(500)  NOT NULL DEFAULT '',
    ADD COLUMN offer_social_insurance_note VARCHAR(1000) NOT NULL DEFAULT '';
