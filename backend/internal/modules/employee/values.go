package employee

import (
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
)

// invalidDate is EMPLOYEE_DATE_INVALID for the JSON name of the date field.
func invalidDate(field string) error { return ErrInvalidDate.With("field", field) }

// parseDate reads an optional YYYY-MM-DD date: "" is no date (nil), anything else that is not a real date is
// EMPLOYEE_DATE_INVALID {field}.
func parseDate(field, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil, invalidDate(field)
	}
	return &t, nil
}

// normalizeGender is the stored form of a gender: male, female or "" (not given). 男 and 女, what imports before the
// CSV normalization wrote, are read as male and female; anything else is EMPLOYEE_GENDER_INVALID.
func normalizeGender(g string) (string, error) {
	switch g {
	case "", "male", "female":
		return g, nil
	case "男":
		return "male", nil
	case "女":
		return "female", nil
	}
	return "", ErrInvalidGender
}

// checkBaseLevel accepts "" (not given) and the six base levels (BASE_LEVEL_LABELS of the frontend).
func checkBaseLevel(l string) error {
	switch BaseLevel(l) {
	case "", LevelIntern, LevelJunior, LevelMid, LevelSenior, LevelStaff, LevelExpert:
		return nil
	}
	return ErrInvalidBaseLevel
}

// checkSalaryFrequency accepts the pay periods of the HR profile form (nil or "" = not given).
func checkSalaryFrequency(f *string) error {
	if f == nil {
		return nil
	}
	switch *f {
	case "", "monthly", "annual", "hourly":
		return nil
	}
	return ErrInvalidSalaryFrequency
}

// checkImportLengths refuses an import cell longer than its column (the form checks the same through the binding
// tags of CreateEmployeeRequest; an import row is not bound).
func checkImportLengths(row *ImportEmployeeRow) error {
	return apperrors.FirstErr(
		apperrors.CheckLen("name", row.Name, 255),
		apperrors.CheckLen("employee_no", row.EmployeeNo, 50),
		apperrors.CheckLen("wecom_userid", row.WeComUserID, 100),
		apperrors.CheckLen("email", row.Email, 255),
		apperrors.CheckLen("phone", row.Phone, 50),
		apperrors.CheckLen("telephone", row.Telephone, 50),
		apperrors.CheckLen("english_name", row.EnglishName, 100),
		apperrors.CheckLen("alias", row.Alias, 100),
		apperrors.CheckLen("position", row.Position, 255),
	)
}
