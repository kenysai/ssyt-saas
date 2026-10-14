package recruit

import "encoding/json"

// decodeStringList reads a JSON array of strings; anything else (NULL, an object, a mixed array) is an empty list.
func decodeStringList(raw []byte) []string {
	out := []string{}
	if len(raw) == 0 {
		return out
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil || list == nil {
		return out
	}
	return list
}
