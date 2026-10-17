package employee

import (
	"errors"
	"fmt"
)

// Import row messages about the workplace and Base地 columns. The import result shows them to the user as they are,
// so they are Chinese; they all live here so that error codes can later be added in one place.

// importWorkplaceError is a workplace cell that does not resolve to a workplace of the row's company.
type importWorkplaceError struct {
	text      string // the cell, trimmed
	company   string // the company's name; "" when it has no workplace at all (so its name was not loaded)
	noCompany bool   // the employee has no company
}

func (e *importWorkplaceError) Error() string {
	switch {
	case e.noCompany:
		return fmt.Sprintf("职场「%s」无法设置：该员工没有所属公司", e.text)
	case e.company == "":
		return fmt.Sprintf("该员工所属公司还没有职场，找不到「%s」", e.text)
	}
	return fmt.Sprintf("公司「%s」没有名为「%s」的职场", e.company, e.text)
}

// importRowMessage is the text of an import row that failed with err; workplace is the row's workplace cell.
func importRowMessage(err error, workplace string) string {
	switch {
	case errors.Is(err, ErrWorkplaceInactive):
		return fmt.Sprintf("职场「%s」已停用，不能再分配给员工", workplace)
	case errors.Is(err, ErrWorkplaceNotFound):
		return fmt.Sprintf("职场「%s」不存在或已删除", workplace)
	case errors.Is(err, ErrWorkplaceCompanyMismatch):
		return fmt.Sprintf("职场「%s」不属于该员工所属的公司", workplace)
	case errors.Is(err, ErrBaseCityTooLong):
		return fmt.Sprintf("Base地不能超过 %d 个字", maxBaseCityLen)
	}
	return err.Error()
}
