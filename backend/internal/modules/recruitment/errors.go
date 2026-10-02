package recruitment

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by the recruitment service/repository. Handlers
// match them with errors.Is (they may be wrapped with %w), so the messages
// can change without breaking status-code mapping.
var (
	ErrJobNotFound              = errors.New("job not found")
	ErrCandidateNotFound        = errors.New("candidate not found")
	ErrApplicationNotFound      = errors.New("application not found")
	ErrInterviewNotFound        = errors.New("interview not found")
	ErrInterviewerNotFound      = errors.New("interviewer not found")
	ErrOfferNotFound            = errors.New("offer not found")
	ErrAttachmentNotFound       = errors.New("candidate attachment not found")
	ErrOnboardingRecordNotFound = errors.New("onboarding record not found")

	// ErrInvalidInput is matched (via errors.Is) by every inputError, i.e.
	// request validation failures raised in the service layer. Maps to 400.
	ErrInvalidInput         = errors.New("invalid input")
	ErrCandidatePhoneExists = errors.New("candidate with this phone already exists")
	ErrInvalidStageChange   = errors.New("invalid status transition")

	ErrOfferNotEditable = errors.New("can only update draft offers")
	ErrOfferNotDraft    = errors.New("can only send draft offers")
	// ErrOfferNotPending is returned when a status change is attempted on an
	// offer that is no longer in the state the transition requires (e.g. a
	// second accept racing the first). Maps to 409.
	ErrOfferNotPending  = errors.New("offer is not in a state that allows this action")
	ErrOfferNotAccepted = errors.New("offer must be accepted before onboarding")

	ErrNoResumeAttachment    = errors.New("candidate has no resume attachment")
	ErrNoStabilityAnswers    = errors.New("candidate has no stability assessment answers")
	ErrTypeSafeNotConfigured = errors.New("typesafe client not configured")
	ErrUploadTooLarge        = errors.New("uploaded file is too large")
	ErrUnsupportedFileType   = errors.New("unsupported file type")
)

// inputError keeps the original human-readable validation message while
// still matching ErrInvalidInput, so handlers can map it to 400.
type inputError struct{ msg string }

func (e *inputError) Error() string        { return e.msg }
func (e *inputError) Is(target error) bool { return target == ErrInvalidInput }

func invalidInput(format string, args ...any) error {
	return &inputError{msg: fmt.Sprintf(format, args...)}
}
