package typesafe

import (
	"strings"
	"testing"
)

func TestMask(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plain mobile", "手机：13800138000，邮箱", "手机：[电话]，邮箱"},
		{"separated 3-4-4 with spaces", "电话 138 0013 8000 请联系", "电话 [电话] 请联系"},
		{"separated with dashes", "138-0013-8000", "[电话]"},
		{"+86 prefix", "+86 138 0013 8000 / +8613800138000", "[电话] / [电话]"},
		{"86- prefix", "86-13800138000", "[电话]"},
		{"0086 prefix", "008613800138000", "[电话]"},
		{"two numbers split by a comma", "13800138000,13900139000", "[电话],[电话]"},
		{"phone at both ends of the text", "13800138000", "[电话]"},
		{"full-width digits", "手机：１３８００１３８０００", "手机：[电话]"},
		{"full-width dash and plus", "＋８６　１３８－００１３－８０００", "[电话]"},
		{"stuck in a longer digit run: not a phone", "订单号 20138001380001234 已发货", "订单号 20138001380001234 已发货"},
		{"digits glued before: not a phone", "ID9913800138000", "ID9913800138000"},
		{"digits glued after: not a phone", "138001380001", "138001380001"},
		{"too short", "1380013800", "1380013800"},
		{"not a mobile prefix", "12800138000", "12800138000"},
		{"email", "mail: zhang.san+job@corp-mail.example.com.cn!", "mail: [邮箱]!"},
		{"full-width at sign", "zhang＠example．com", "[邮箱]"},
		{"id card", "身份证 11010519491231002X 已核验", "身份证 [证件号] 已核验"},
		{"id card lower x", "11010519491231002x", "[证件号]"},
		{"18 digits that are not an id (month 13)", "110105194913310021", "110105194913310021"},
		{"url keeps the host", "主页 https://github.com/zhangsan/secret-repo?tab=1 和 www.linkedin.com/in/zhangsan。", "主页 [链接 github.com] 和 [链接 linkedin.com]。"},
		{"company and school stay", "2019-2022 北京字节跳动科技有限公司 清华大学", "2019-2022 北京字节跳动科技有限公司 清华大学"},
		{"years and salaries stay", "2020.07 - 至今，月薪 25000，3 年经验", "2020.07 - 至今，月薪 25000，3 年经验"},
	}
	for _, tc := range cases {
		if got := Mask(tc.in); got != tc.want {
			t.Errorf("%s:\n  in   %q\n  got  %q\n  want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestMaskNames(t *testing.T) {
	in := "王小明 毕业于清华。联系人：王小明（Wang Xiaoming）。同事王小红也在。"
	got := Mask(in, "王小明", "wang xiaoming", "王", " ", "王小红")
	want := "[候选人] 毕业于清华。联系人：[候选人]（[候选人]）。同事[候选人]也在。"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// a one-character "name" would erase every 王 and 小 in the text: ignored
	if got := Mask("王府井", "王"); got != "王府井" {
		t.Errorf("one-character name was applied: %q", got)
	}
	// the longest name goes first, so "王小明" is not left as "[候选人]明"
	if got := Mask("王小明", "王小", "王小明"); got != "[候选人]" {
		t.Errorf("shorter name masked first: %q", got)
	}
	if got := Mask("a.b (c)", "a.b", "(c)"); got != "[候选人] [候选人]" {
		t.Errorf("regexp metacharacters in a name must be literal: %q", got)
	}
}

func TestMaskLeavesNoIdentifierInARealisticResume(t *testing.T) {
	resume := `姓名：张伟  手机：138 0013 8000  邮箱：zhangwei@example.com
身份证：11010519491231002X  GitHub: https://github.com/zhangwei
2018.03 - 至今 示例科技有限公司 高级后端工程师
联系人张伟，备用电话 +86-139-0013-9000。`
	out := Mask(resume, "张伟")
	for _, leak := range []string{"张伟", "13800138000", "138 0013", "zhangwei", "11010519491231002X", "139-0013", "github.com/zhangwei"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q survived the mask:\n%s", leak, out)
		}
	}
	for _, kept := range []string{"示例科技有限公司", "高级后端工程师", "2018.03 - 至今"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q was removed:\n%s", kept, out)
		}
	}
}
