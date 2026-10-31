package employee

import (
	"errors"
)

// importRowError is how an import row that failed with err is reported: the workplace errors name the row's
// workplace cell; every other error is reported as it is (see apperrors.RowError).
func importRowError(err error, workplace string) error {
	switch {
	case errors.Is(err, ErrWorkplaceInactive):
		return ErrImportWorkplaceInactive.With("workplace", workplace)
	case errors.Is(err, ErrWorkplaceNotFound):
		return ErrImportWorkplaceDeleted.With("workplace", workplace)
	}
	return err
}
