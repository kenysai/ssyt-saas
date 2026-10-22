package resumetext

import "time"

// The caps on what a resume upload may be. They are the contract of the intake endpoints: the handlers read
// them from here so the numbers (and the hints shown to the user) are written down once.
const (
	// MaxFileBytes is the size of one resume file.
	MaxFileBytes = 20 << 20
	// MaxBatchFiles and MaxBatchBytes bound one batch import.
	MaxBatchFiles = 100
	MaxBatchBytes = 200 << 20
	// MultipartMemory is how much of a multipart upload is kept in memory; the rest goes to temporary files.
	MultipartMemory = 32 << 20
	// BodySlack is the allowance on top of the files for the multipart framing and the form fields.
	BodySlack = 1 << 20

	// MinTextRunes is the least text a resume must yield to be worth cleaning (rims: 40 characters).
	MinTextRunes = 40
	// MaxTextRunes caps the extracted text that is kept.
	MaxTextRunes = 200_000

	// MaxDocxUncompressed is the most a DOCX may unpack to (zip bomb guard), MaxZipEntries its entry count.
	MaxDocxUncompressed = 50 << 20
	MaxZipEntries       = 5000

	// MaxPDFPages is how many pages text is read from; MaxVisionPages how many are rendered for a vision model.
	MaxPDFPages    = 30
	MaxVisionPages = 5
	// VisionImageSide is the longest side, in pixels, of a rendered page; MaxVisionImageBytes the size of one.
	VisionImageSide     = 1600
	MaxVisionImageBytes = 3 << 20
	// MaxImageBytes and MaxImageSide bound a resume uploaded as a picture.
	MaxImageBytes = 8 << 20
	MaxImageSide  = 10000

	// ToolTimeout bounds one run of an external converter (pdftotext, antiword, pdftoppm) and of the in-process
	// PDF reader.
	ToolTimeout = 30 * time.Second
)
