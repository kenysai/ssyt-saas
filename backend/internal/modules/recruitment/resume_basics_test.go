package recruitment

import "testing"

func TestExtractResumeBasics(t *testing.T) {
	text := "张三\n手机: 13800001234\n邮箱: zhangsan@example.com\n5年开发经验\n"

	basics := ExtractResumeBasics(text)

	if basics.Name != "张三" {
		t.Errorf("Name = %q, want %q", basics.Name, "张三")
	}
	if basics.Phone != "13800001234" {
		t.Errorf("Phone = %q, want %q", basics.Phone, "13800001234")
	}
	if basics.Email != "zhangsan@example.com" {
		t.Errorf("Email = %q, want %q", basics.Email, "zhangsan@example.com")
	}
	if basics.YearsOfExperience != 5 {
		t.Errorf("YearsOfExperience = %d, want 5", basics.YearsOfExperience)
	}
}

func TestExtractResumeBasicsWithLabel(t *testing.T) {
	text := "个人简历\n姓名: 李四\nName: ignored\n电话 13900001234"

	basics := ExtractResumeBasics(text)

	if basics.Name != "李四" {
		t.Errorf("Name = %q, want %q", basics.Name, "李四")
	}
	if basics.Phone != "13900001234" {
		t.Errorf("Phone = %q, want %q", basics.Phone, "13900001234")
	}
}

func TestExtractResumeBasicsEmpty(t *testing.T) {
	basics := ExtractResumeBasics("")
	if basics.Name != "" || basics.Phone != "" || basics.Email != "" || basics.YearsOfExperience != 0 {
		t.Errorf("ExtractResumeBasics(\"\") = %+v, want all zero values", basics)
	}
}
