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

func TestExamRedactLeavesOrdinaryNumbersAlone(t *testing.T) {
	in := "2018.03 - 2021.06 在示例公司，团队 12 人，QPS 5000，用户 1234567 万，版本 1.2.3，订单 100000 笔。"
	if got := examRedactContacts(in, "张三"); got != in {
		t.Errorf("an ordinary text changed:\n%s", got)
	}
	if got := examRedactContacts("联系方式见第 12 页", ""); got != "联系方式见第 12 页" {
		t.Errorf("changed: %s", got)
	}
}
