package recruit

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// The three prompts are rims' word for word (backend/app/ai_service.py CLEAN_MASTER_PROMPT, ANALYZE_MASTER_PROMPT,
// PARSE_SYSTEM_PROMPT); the hashes were taken from the Python strings themselves. A reworded prompt changes what
// every resume is read and scored as, so it must be a decision, not an accident: if you mean to change one,
// change it here knowingly.
func TestPromptsAreRimsVerbatim(t *testing.T) {
	for _, tc := range []struct{ name, text, sha string }{
		{"cleanMasterPrompt", cleanMasterPrompt, "275ad3e2fd79132770dd1c4442aef63c57ce989dc4a483b4b9a7d8aed2fd4c9d"},
		{"analyzeMasterPrompt", analyzeMasterPrompt, "216af9dd7bdee40dd10a3e0d0c1707f47803787649efb92e8f6bb1e661fec27b"},
		{"parseStructurePrompt", parseStructurePrompt, "cd590443d5554a7c04614d0f5560c69ed57f6c98b0744c841f5b90902acc9ea0"},
	} {
		sum := sha256.Sum256([]byte(tc.text))
		if got := hex.EncodeToString(sum[:]); got != tc.sha {
			t.Errorf("%s differs from rims' text: sha256 %s, want %s", tc.name, got, tc.sha)
		}
	}
}
