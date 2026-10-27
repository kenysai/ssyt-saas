-- 000206: Backfill employee hire_date, project_assignment join_date, and company display_name
-- Backfill hire_date and join_date across employees and project_assignments

UPDATE project_assignments SET join_date = '2020-03-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10004') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10026') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10016') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-05-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10088') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10222') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10304') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-08-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10097') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10082') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10268') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-07-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10102') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-09-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10112') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-03-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10103') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-10-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10020') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-11-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10021') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-07-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10010') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2021-09-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10063') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10358') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10160') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10141') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10156') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10306') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-11-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10196') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10506') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10261') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10546') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10138') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10078') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10365') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10105') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10417') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10018') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-05-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10033') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10071') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-05'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10139') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10083') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10405') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10549') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10153') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10175') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10552') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10551') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10267') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10308') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10479') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10099') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10474') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10048') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10467') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-12-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10353') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10019') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10029') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-11-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10193') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10446') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10281') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-08-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10106') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10205') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10517') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10177') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10292') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10489') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10553') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10512') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10329') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10030') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10199') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10023') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10332') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10523') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-08-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10008') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10264') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10468') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10367') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10022') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10427') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10333') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10290') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10440') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10413') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10534') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10361') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-12-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10356') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-02-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10247') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10270') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10218') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10058') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10313') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10374') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10301') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10307') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10535') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10334') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10351') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10284') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-12-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10341') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10526') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10436') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-12-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10349') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10511') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10324') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10466') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10062') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10263') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10208') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10357') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10080') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10336') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10070') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10433') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10435') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10459') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-05-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10085') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10331') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10400') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10483') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10186') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10339') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10429') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10017') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10404') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10124') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10528') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-05'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10250') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10482') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10543') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10431') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10416') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10430') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10278') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10342') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10227') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10475') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10044') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10464') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-01-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10232') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10074') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10470') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10420') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10378') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10126') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10496') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10554') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10372') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10502') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10494') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10544') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10537') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10503') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10283') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10297') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10217') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10460') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10234') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-11-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10198') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10258') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10288') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10491') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10337') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10187') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10253') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10229') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10257') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10476') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10504') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10456') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10167') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10262') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10438') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10414') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10442') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10513') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-02-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10246') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10256') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10419') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10213') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10548') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10295') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-08-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10005') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10236') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-02-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10242') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10248') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-02-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10245') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10316') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10210') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10327') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10212') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10015') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10422') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10382') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10392') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10387') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10394') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10455') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10385') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10393') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-09-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10166') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10164') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10108') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10355') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-05-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'JJ10098') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10319') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10007') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BD007') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-12-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY011') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = '无') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZJS004') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'XT001') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'XWCS001') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = '罗东') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY015') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BY001') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY014') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-05'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY009') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY010') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10558 张凯1: NULL -> 2021-07-30 (盛世云图员工信息.xls(BU2 张凯))
UPDATE employees SET hire_date = '2021-07-30'::date, updated_at = NOW() WHERE employee_no = 'SS10558' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
-- SS10559 王荣轩: NULL -> 2022-09-26 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2022-09-26'::date, updated_at = NOW() WHERE employee_no = 'SS10559' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
-- SS10560 邵京: NULL -> 2021-09-06 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2021-09-06'::date, updated_at = NOW() WHERE employee_no = 'SS10560' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10560') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10561 姚永君: NULL -> 2021-09-01 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2021-09-01'::date, updated_at = NOW() WHERE employee_no = 'SS10561' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
-- SS10567 王庆月: NULL -> 2021-10-18 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2021-10-18'::date, updated_at = NOW() WHERE employee_no = 'SS10567' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10569') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10570') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10571') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10572') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10573') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10574 李皞: NULL -> 2025-03-07 (join_date fallback)
UPDATE employees SET hire_date = '2025-03-07'::date, updated_at = NOW() WHERE employee_no = 'SS10574' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10574') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10575') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10576') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10577') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10578') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10579') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10580') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10581') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10582') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10583') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10584') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10591 杨慎远: NULL -> 2026-10-10 (join_date fallback)
UPDATE employees SET hire_date = '2026-10-10'::date, updated_at = NOW() WHERE employee_no = 'SS10591' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10591') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10592 金叶: NULL -> 2024-07-17 (join_date fallback)
UPDATE employees SET hire_date = '2024-07-17'::date, updated_at = NOW() WHERE employee_no = 'SS10592' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10592') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10593 杨向杰: NULL -> 2024-07-29 (join_date fallback)
UPDATE employees SET hire_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_no = 'SS10593' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10593') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10595 彭坤: NULL -> 2024-06-24 (join_date fallback)
UPDATE employees SET hire_date = '2024-06-24'::date, updated_at = NOW() WHERE employee_no = 'SS10595' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10595') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10596 王谦: NULL -> 2023-11-27 (join_date fallback)
UPDATE employees SET hire_date = '2023-11-27'::date, updated_at = NOW() WHERE employee_no = 'SS10596' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-11-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10596') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10597 王晓伟: NULL -> 2024-06-17 (join_date fallback)
UPDATE employees SET hire_date = '2024-06-17'::date, updated_at = NOW() WHERE employee_no = 'SS10597' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10597') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10598 张小祥: NULL -> 2025-02-28 (join_date fallback)
UPDATE employees SET hire_date = '2025-02-28'::date, updated_at = NOW() WHERE employee_no = 'SS10598' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10598') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10599 盛奇方: NULL -> 2026-09-08 (join_date fallback)
UPDATE employees SET hire_date = '2026-09-08'::date, updated_at = NOW() WHERE employee_no = 'SS10599' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10599') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10600 陈强: NULL -> 2024-09-06 (join_date fallback)
UPDATE employees SET hire_date = '2024-09-06'::date, updated_at = NOW() WHERE employee_no = 'SS10600' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10600') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10603 裴迷迷: NULL -> 2021-11-18 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2021-11-18'::date, updated_at = NOW() WHERE employee_no = 'SS10603' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
-- SS10607 王冲: NULL -> 2024-08-16 (join_date fallback)
UPDATE employees SET hire_date = '2024-08-16'::date, updated_at = NOW() WHERE employee_no = 'SS10607' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10607') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10608 文科: NULL -> 2023-12-18 (join_date fallback)
UPDATE employees SET hire_date = '2023-12-18'::date, updated_at = NOW() WHERE employee_no = 'SS10608' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10608') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10609 邱昌雷: NULL -> 2024-06-03 (join_date fallback)
UPDATE employees SET hire_date = '2024-06-03'::date, updated_at = NOW() WHERE employee_no = 'SS10609' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10609') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10610 卓大松: NULL -> 2026-09-01 (join_date fallback)
UPDATE employees SET hire_date = '2026-09-01'::date, updated_at = NOW() WHERE employee_no = 'SS10610' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10610') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10611 秦璐: NULL -> 2023-04-28 (join_date fallback)
UPDATE employees SET hire_date = '2023-04-28'::date, updated_at = NOW() WHERE employee_no = 'SS10611' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-04-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10611') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10612 孙朋朋: NULL -> 2026-08-03 (join_date fallback)
UPDATE employees SET hire_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_no = 'SS10612' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10612') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10613 赵巧丽: NULL -> 2023-04-28 (join_date fallback)
UPDATE employees SET hire_date = '2023-04-28'::date, updated_at = NOW() WHERE employee_no = 'SS10613' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-04-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10613') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10614 南鑫宏: NULL -> 2026-06-15 (join_date fallback)
UPDATE employees SET hire_date = '2026-06-15'::date, updated_at = NOW() WHERE employee_no = 'SS10614' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10614') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10615 金武杰: NULL -> 2024-08-21 (join_date fallback)
UPDATE employees SET hire_date = '2024-08-21'::date, updated_at = NOW() WHERE employee_no = 'SS10615' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10615') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10616 张琪琳: NULL -> 2024-10-21 (join_date fallback)
UPDATE employees SET hire_date = '2024-10-21'::date, updated_at = NOW() WHERE employee_no = 'SS10616' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10616') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10617') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10618 周瑞鑫: NULL -> 2024-09-25 (join_date fallback)
UPDATE employees SET hire_date = '2024-09-25'::date, updated_at = NOW() WHERE employee_no = 'SS10618' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10618') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10619 邹扬: NULL -> 2025-04-21 (join_date fallback)
UPDATE employees SET hire_date = '2025-04-21'::date, updated_at = NOW() WHERE employee_no = 'SS10619' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10619') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10620 姚硕: NULL -> 2025-01-20 (join_date fallback)
UPDATE employees SET hire_date = '2025-01-20'::date, updated_at = NOW() WHERE employee_no = 'SS10620' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10620') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10621 耿丁山: NULL -> 2023-12-11 (join_date fallback)
UPDATE employees SET hire_date = '2023-12-11'::date, updated_at = NOW() WHERE employee_no = 'SS10621' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10621') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10622') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10623') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10624') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10625') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10626') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10627') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10628') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10629 陈哲: NULL -> 2026-07-23 (join_date fallback)
UPDATE employees SET hire_date = '2026-07-23'::date, updated_at = NOW() WHERE employee_no = 'SS10629' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10629') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10630 田大军: NULL -> 2025-04-11 (join_date fallback)
UPDATE employees SET hire_date = '2025-04-11'::date, updated_at = NOW() WHERE employee_no = 'SS10630' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10630') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10631 蒋恒: NULL -> 2025-05-07 (join_date fallback)
UPDATE employees SET hire_date = '2025-05-07'::date, updated_at = NOW() WHERE employee_no = 'SS10631' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10631') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10632 于广威: NULL -> 2025-05-27 (join_date fallback)
UPDATE employees SET hire_date = '2025-05-27'::date, updated_at = NOW() WHERE employee_no = 'SS10632' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10632') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10633 李全: NULL -> 2025-07-07 (join_date fallback)
UPDATE employees SET hire_date = '2025-07-07'::date, updated_at = NOW() WHERE employee_no = 'SS10633' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10633') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10634 胡延钊: NULL -> 2025-08-20 (join_date fallback)
UPDATE employees SET hire_date = '2025-08-20'::date, updated_at = NOW() WHERE employee_no = 'SS10634' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10634') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10635') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10637 陈旭: NULL -> 2024-10-21 (join_date fallback)
UPDATE employees SET hire_date = '2024-10-21'::date, updated_at = NOW() WHERE employee_no = 'SS10637' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10637') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10638 李势明: NULL -> 2025-08-27 (join_date fallback)
UPDATE employees SET hire_date = '2025-08-27'::date, updated_at = NOW() WHERE employee_no = 'SS10638' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10638') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10639 孔德文: NULL -> 2025-09-08 (join_date fallback)
UPDATE employees SET hire_date = '2025-09-08'::date, updated_at = NOW() WHERE employee_no = 'SS10639' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10639') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10640 郑杰: NULL -> 2025-09-17 (join_date fallback)
UPDATE employees SET hire_date = '2025-09-17'::date, updated_at = NOW() WHERE employee_no = 'SS10640' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10640') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10641 谢坤: NULL -> 2026-02-02 (join_date fallback)
UPDATE employees SET hire_date = '2026-02-02'::date, updated_at = NOW() WHERE employee_no = 'SS10641' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10641') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10642 杜雪梅: NULL -> 2025-09-15 (join_date fallback)
UPDATE employees SET hire_date = '2025-09-15'::date, updated_at = NOW() WHERE employee_no = 'SS10642' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10642') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10643 龚先鑫: NULL -> 2025-09-19 (join_date fallback)
UPDATE employees SET hire_date = '2025-09-19'::date, updated_at = NOW() WHERE employee_no = 'SS10643' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10643') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10644 韩波: NULL -> 2026-08-04 (join_date fallback)
UPDATE employees SET hire_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_no = 'SS10644' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10644') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10645 李龙燕: NULL -> 2026-02-05 (join_date fallback)
UPDATE employees SET hire_date = '2026-02-05'::date, updated_at = NOW() WHERE employee_no = 'SS10645' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-05'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10645') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10646 王玉淋: NULL -> 2026-02-26 (join_date fallback)
UPDATE employees SET hire_date = '2026-02-26'::date, updated_at = NOW() WHERE employee_no = 'SS10646' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10646') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10647 石鑫: NULL -> 2026-08-04 (join_date fallback)
UPDATE employees SET hire_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_no = 'SS10647' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10647') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10648 唐瑞雪: NULL -> 2026-08-04 (join_date fallback)
UPDATE employees SET hire_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_no = 'SS10648' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10648') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10649 刘佐威: NULL -> 2026-08-04 (join_date fallback)
UPDATE employees SET hire_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_no = 'SS10649' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10649') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-12-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10650') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10655 张朦: NULL -> 2023-11-01 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2023-11-01'::date, updated_at = NOW() WHERE employee_no = 'SS10655' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-11-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10655') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10656 王鹏升: NULL -> 2023-10-30 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2023-10-30'::date, updated_at = NOW() WHERE employee_no = 'SS10656' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-11-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10656') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10657 李祥振: NULL -> 2022-08-01 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2022-08-01'::date, updated_at = NOW() WHERE employee_no = 'SS10657' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10657') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10658') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10659') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10660') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10661') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10662') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10663 张凯: NULL -> 2025-12-29 (BU10-人员管控表.xlsx(张凯))
UPDATE employees SET hire_date = '2025-12-29'::date, updated_at = NOW() WHERE employee_no = 'SS10663' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10663') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-01-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10664') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10665') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10666 赵旋: NULL -> 2023-04-28 (join_date fallback)
UPDATE employees SET hire_date = '2023-04-28'::date, updated_at = NOW() WHERE employee_no = 'SS10666' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-04-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10666') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-03-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'YD00001') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-08-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'HE00002') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-03-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'YD00002') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- YD00003 王晓磊: NULL -> 2025-08-11 (join_date fallback)
UPDATE employees SET hire_date = '2025-08-11'::date, updated_at = NOW() WHERE employee_no = 'YD00003' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'YD00003') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'YD00004') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10669') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- DC00002 李灵斌: NULL -> 2024-07-11 (join_date fallback)
UPDATE employees SET hire_date = '2024-07-11'::date, updated_at = NOW() WHERE employee_no = 'DC00002' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00002') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2022-10-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10671') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10674') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10675 丁志鹏: 2026-01-01 -> 2024-11-27 (join_date fallback)
UPDATE employees SET hire_date = '2024-11-27'::date, updated_at = NOW() WHERE employee_no = 'SS10675' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-11-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10675') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10676 李江荣: 2026-01-01 -> 2025-10-01 (盛世云图员工信息.xls)
UPDATE employees SET hire_date = '2025-10-01'::date, updated_at = NOW() WHERE employee_no = 'SS10676' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10676') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZJS00005') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00016') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZJS00006') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00017') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00018') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00019') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00020') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10678') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00021') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00022') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZJS00007') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BD00008') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZJS00008') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00024') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00025') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BD00010') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00026') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-05-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'YX00002') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-02-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00006') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZJS00009') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'ZR00001') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00027') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BD00011') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BD00012') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'BD00013') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00028') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00029') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-05'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00007') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00008') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10679') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00009') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00010') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00011') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-03-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00012') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00013') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00014') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00015') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00016') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00017') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00018') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00019') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00020') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00021') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00022') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00023') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-21'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00024') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-10-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00025') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00026') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00027') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10680') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00028') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2020-11-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10681') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00029') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00030') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00031') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'CY00030') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00032') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10682') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10683') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00033') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00034') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00035') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00036') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00037') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00038') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00039') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00040') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00041') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00042') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00043') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00044') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00045') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00046') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00047') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
-- SS10684 杨旭奎: 2026-01-01 -> 2021-05-10 (join_date fallback)
UPDATE employees SET hire_date = '2021-05-10'::date, updated_at = NOW() WHERE employee_no = 'SS10684' AND (hire_date IS NULL OR hire_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2021-05-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10684') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2023-12-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00048') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00049') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10685') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00050') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00051') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00052') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00053') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00054') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00055') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00056') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00057') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00058') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00059') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00060') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00061') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-05'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00062') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00063') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00064') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00065') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-08-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00066') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00067') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00068') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00069') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00070') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-12'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00071') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-14'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00072') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00073') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00074') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00075') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00076') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00077') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00078') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00079') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00080') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-01-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00081') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00082') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00083') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00084') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00085') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00086') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-04-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00087') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00088') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-05-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00089') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00090') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00091') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-22'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00092') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00093') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-10-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00094') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-03'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10686') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00095') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-30'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00096') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-10-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00097') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-06-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00098') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-07-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00099') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-04'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00100') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-06-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00101') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00102') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-06'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00103') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-09-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00104') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-02-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00105') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-03-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00106') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-07'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00107') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00108') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-05-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00109') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-04-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00110') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00111') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00112') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00113') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00114') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00115') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00116') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00117') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-08-20'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00118') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-04-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00119') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00120') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-31'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00121') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-03-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00122') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-10'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00123') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-05-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00124') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-28'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00125') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-07-09'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00126') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-23'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00127') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-06-19'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00128') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00129') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00130') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-02-02'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00131') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2024-07-29'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00132') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00133') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-18'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00134') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00135') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00136') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-16'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00137') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-17'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00138') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00139') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-12-15'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00140') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-10-11'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00141') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-13'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00142') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-11-27'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00143') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2025-09-25'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00144') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-24'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00145') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-08-26'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00146') AND (join_date IS NULL OR join_date = '2026-01-01'::date);
UPDATE project_assignments SET join_date = '2026-09-01'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'DC00147') AND (join_date IS NULL OR join_date = '2026-01-01'::date);

-- Mutual fallback between employees.hire_date and project_assignments.join_date
UPDATE employees e
SET hire_date = sub.min_join_date, updated_at = NOW()
FROM (
  SELECT employee_id, MIN(join_date) AS min_join_date
  FROM project_assignments
  WHERE join_date IS NOT NULL AND join_date <> '2026-01-01'::date
  GROUP BY employee_id
) sub
WHERE e.id = sub.employee_id
  AND (e.hire_date IS NULL OR e.hire_date = '2026-01-01'::date);

UPDATE project_assignments pa
SET join_date = e.hire_date, updated_at = NOW()
FROM employees e
WHERE pa.employee_id = e.id
  AND (pa.join_date IS NULL OR pa.join_date = '2026-01-01'::date)
  AND e.hire_date IS NOT NULL
  AND e.hire_date <> '2026-01-01'::date;

-- SS10600 陈强 (BU6 原风控组): NULL -> 2025-04-08 (入项时间 45755)
UPDATE employees SET hire_date = '2025-04-08'::date, updated_at = NOW() WHERE employee_no = 'SS10600';
UPDATE project_assignments SET join_date = '2025-04-08'::date, updated_at = NOW() WHERE employee_id = (SELECT id FROM employees WHERE employee_no = 'SS10600') AND (join_date IS NULL OR join_date = '2026-01-01'::date OR join_date = '2024-09-06'::date);


-- Update companies.display_name with concise external display names
UPDATE companies SET display_name = '盛世云图', updated_at = NOW() WHERE name = '江苏盛世云图数字科技有限公司';
UPDATE companies SET display_name = '上海耀东', updated_at = NOW() WHERE name = '上海耀东信息科技有限公司';
UPDATE companies SET display_name = '北京独创', updated_at = NOW() WHERE name = '北京独创时代科技有限公司';
UPDATE companies SET display_name = '四川奇呱', updated_at = NOW() WHERE name = '四川奇呱科技有限公司';
UPDATE companies SET display_name = '南通华恩', updated_at = NOW() WHERE name = '南通华恩网络科技有限公司';
UPDATE companies SET display_name = '一夕科技', updated_at = NOW() WHERE name = '一夕科技有限公司';
UPDATE companies SET display_name = '常州程耀', updated_at = NOW() WHERE name = '常州程耀数字科技有限公司';
UPDATE companies SET display_name = '江苏博到', updated_at = NOW() WHERE name = '江苏博到信息科技有限公司';
UPDATE companies SET display_name = '上海庄锦数', updated_at = NOW() WHERE name = '上海庄锦数科技有限公司';
UPDATE companies SET display_name = '中软国际', updated_at = NOW() WHERE name = '中软国际科技服务有限公司';
