# Test fixtures

Everything here is synthetic: the people, companies, phone numbers and mail addresses are made up. No real
resume is ever put in this repository.

`sample.pdf` is a one-line PDF ("Hello Resume").

`golden/` holds the golden samples of text extraction (see pdf_test.go for what each one shows):

| file | made by | notes |
|---|---|---|
| `chrome-single-column.pdf` | headless Chrome, print to PDF, from an HTML resume | embedded font; the pure-Go reader returns noise, poppler is right |
| `chrome-two-column.pdf` | headless Chrome, from an HTML table layout | the Go reader returns Kangxi radicals ("⼈" for "人"), poppler plain characters |
| `cjk-predefined-cmap.pdf` | `mkcjkpdf.py` | STSong-Light, not embedded, UniGB-UCS2-H CMap: needs poppler-data |
| `cjk-predefined-cmap-8pages.pdf` | `mkcjkpdf.py out.pdf 8` | eight pages, for the page cap of the renderer |
| `scanned-image-only.pdf` | headless Chrome printing a screenshot of the resume | a picture only, no text layer |
| `resume-single-column.docx`, `resume-two-column.docx`, `resume-single-column.doc` | macOS `textutil -convert docx|doc` from the same HTML | the .doc is a real Word 97 OLE file |

`mkcjkpdf.py` writes the CJK PDFs: `python3 -I mkcjkpdf.py out.pdf [pages]`.

The tests that need the real converters (pdftotext, pdftoppm, antiword) skip when a tool is missing, which is the
case on a developer machine; `make test-tools` runs them in an Alpine image built like the backend image.
