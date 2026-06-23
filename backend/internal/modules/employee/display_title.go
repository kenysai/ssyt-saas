package employee

// BASE_LEVEL_LABELS maps BaseLevel to Chinese label
var BASE_LEVEL_LABELS = map[BaseLevel]string{
	LevelIntern:  "实习",
	LevelJunior:  "初级",
	LevelMid:     "中级",
	LevelSenior:  "高级",
	LevelStaff:   "资深",
	LevelExpert:   "专家",
}

// computeDisplayTitle computes the display title for an employee (等级+岗位)
func computeDisplayTitle(emp *Employee) string {
	levelLabel := BASE_LEVEL_LABELS[emp.BaseLevel]

	if emp.Position == nil || *emp.Position == "" {
		return levelLabel
	}

	positionName := *emp.Position

	// 智能拼接：避免重复（如岗位名已是"高级产品经理")
	if hasPrefix(positionName, levelLabel) {
		return positionName
	}

	return levelLabel + positionName
}

// hasPrefix checks if position name starts with level label
func hasPrefix(position, level string) bool {
	return len(position) >= len(level) && position[:len(level)] == level
}