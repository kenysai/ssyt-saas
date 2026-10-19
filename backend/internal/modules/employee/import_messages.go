package employee

import (
	"errors"
)

// importWorkplaceError is a workplace cell that does not resolve to a workplace of the row's company: text is the
// cell (trimmed), company the company's name ("" when it has no workplace at all, so its name was not loaded),
// noCompany that the employee has no company.
func importWorkplaceError(text, company string, noCompany bool) error {
	switch {
	case noCompany:
		return ErrImportWorkplaceNoCompany.With("workplace", text)
	case company == "":
		return ErrImportCompanyHasNoWorkplaces.With("workplace", text)
	}
	return ErrImportWorkplaceNotFound.With("company", company, "workplace", text)
}

// importRowError is how an import row that failed with err is reported: the workplace errors name the row's
// workplace cell; every other error is reported as it is (see apperrors.RowError).
func importRowError(err error, workplace string) error {
	switch {
	case errors.Is(err, ErrWorkplaceInactive):
		return ErrImportWorkplaceInactive.With("workplace", workplace)
	case errors.Is(err, ErrWorkplaceNotFound):
		return ErrImportWorkplaceDeleted.With("workplace", workplace)
	case errors.Is(err, ErrWorkplaceCompanyMismatch):
		return ErrImportWorkplaceCompanyMismatch.With("workplace", workplace)
	}
	return err
}
