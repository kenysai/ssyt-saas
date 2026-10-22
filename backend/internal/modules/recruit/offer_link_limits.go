package recruit

// maxPhoneAttempts is how many wrong guesses of the phone digits a link allows before it is locked. The same
// number is the CHECK of offers.phone_verify_attempts (chk_offers_attempts_cap) and is spelled in SQL by
// maxPhoneAttemptsSQL.
const (
	maxPhoneAttempts    = 5
	maxPhoneAttemptsSQL = "5"
)
