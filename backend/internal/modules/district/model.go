// Package district reads the province/city dictionary of migration 000236: the two levels of the GB/T 2260
// administrative codes that replaced the hand-kept list of cities. It is read-only: the dataset is generated
// once by the migration, and who may order or switch off an entry of it is a settings question, not this API's.
package district

// District is one row of the dictionary: a province, a direct-controlled city or a special administrative
// region (level 1), or a city under one (level 2, parent_code names its province).
type District struct {
	Code string `json:"code"` // GB/T 2260 six-digit code, the primary key and what an employee stores
	Name string `json:"name"` // the short name a reader writes: 杭州, 内蒙古, 阿坝藏族羌族自治州
	// EnName is what the place is called in the English interface (Hangzhou, Hohhot, Hong Kong), the pinyin of the
	// name apart from the places English names differently (migration 000243). Empty for the long names that read
	// better in their own language — a caller falls back to Name then.
	EnName string `json:"en_name"`
	// Level is 1 for a province and 2 for a city. The whole region rows (北京, 香港) are level 1: a Base地 may be
	// a province on its own.
	Level int `json:"level"`
	// ParentCode is the code of the province a city belongs to; null for a province.
	ParentCode *string `json:"parent_code"`
}
