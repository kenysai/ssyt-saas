package recruit

import "encoding/json"

// pickPublic cuts the data of an archive row down to the columns its batch makes public and says how many columns
// it hid. It fails closed: data that is not a JSON object, or a batch with no public column, gives an empty object.
// This is the one place where a hint for a recruiter is made out of a row (see FindArchiveHits).
func pickPublic(data json.RawMessage, public []string) (json.RawMessage, int) {
	var all map[string]json.RawMessage
	if json.Unmarshal(data, &all) != nil || all == nil {
		return json.RawMessage(`{}`), 0
	}
	open := make(map[string]bool, len(public))
	for _, f := range public {
		open[f] = true
	}
	shown := make(map[string]json.RawMessage, len(public))
	for k, v := range all {
		if open[k] {
			shown[k] = v
		}
	}
	out, err := json.Marshal(shown)
	if err != nil {
		return json.RawMessage(`{}`), len(all)
	}
	return out, len(all) - len(shown)
}
