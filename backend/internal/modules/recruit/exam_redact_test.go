package recruit

import (
	"strings"
	"testing"
)

func TestExamRedactContacts(t *testing.T) {
	resume := "姓名：王小明\n手机：138 0013 8000\n备用电话：+86-139-0000-1111\n邮箱：xiaoming@example.com\n" +
		"身份证：11010519900307123X\n微信：wang_xm_2020\n微信号: abc123\n" +
		"王小明，2018 年加入示例科技有限公司，负责订单系统。订单号 2013800138000123 与工号 12345678901234。"
	got := examRedactContacts(resume, "王小明")
	for _, leak := range []string{"138 0013 8000", "139-0000-1111", "xiaoming@example.com", "11010519900307123X", "wang_xm_2020", "abc123", "王小明"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q is still in the text:\n%s", leak, got)
		}
	}
	for _, keep := range []string{"示例科技有限公司", "订单系统", "[电话]", "[邮箱]", "[证件号]", "[微信]", "[候选人]", "2013800138000123", "12345678901234"} {
		if !strings.Contains(got, keep) {
			t.Errorf("%q should be there:\n%s", keep, got)
		}
	}
}

func TestExamRedactOtherChatIdsAndLandlines(t *testing.T) {
	resume := "WeChat: wang_xm_2020\nVX：wxid_abc123\nv信: abc_999\nQQ：12345678\nQQ号: 87654321\nwechat id: foo_bar9\n" +
		"微信号 abcdef12\n微信 ID: zzz111\n座机：010-62345678，021 6234567，(0755)12345678"
	got := examRedactContacts(resume, "")
	for _, leak := range []string{"wang_xm_2020", "wxid_abc123", "abc_999", "12345678", "87654321", "foo_bar9", "abcdef12", "zzz111", "62345678", "6234567"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q is still in the text:\n%s", leak, got)
		}
	}
	// project and product names that look alike stay
	in := "负责 QQ 音乐的推荐，微信小程序开发，在 wx 平台上线，加入 2018-03 到 2021-06，订单 010 号"
	if got := examRedactContacts(in, ""); got != in {
		t.Errorf("ordinary text changed:\n%s", got)
	}
}

func TestExamRedactLeavesOrdinaryNumbersAlone(t *testing.T) {
	in := "2018.03 - 2021.06 在示例公司，团队 12 人，QPS 5000，用户 1234567 万，版本 1.2.3，订单 100000 笔。"
	if got := examRedactContacts(in, "张三"); got != in {
		t.Errorf("an ordinary text changed:\n%s", got)
	}
	if got := examRedactContacts("联系方式见第 12 页", ""); got != "联系方式见第 12 页" {
		t.Errorf("changed: %s", got)
	}
}
