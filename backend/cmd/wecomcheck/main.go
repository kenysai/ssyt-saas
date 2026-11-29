// Command wecomcheck answers one question before an employee push is built: can the configured WeCom credentials write
// the address book? It probes every configured secret (the application secret WECOM_SECRET and the address-book sync
// secret WECOM_CONTACTS_SECRET) and reports, for each, whether the token works, what can be read, and whether write
// permission is there.
//
// The write probe updates a member id that does not exist: WeCom checks the permission first and answers 60111 (member
// not found) when the credential may write, 48002 / 48009 / 60011 when it may not, so nothing in the enterprise
// changes. Since 2022 WeCom also refuses to let the address-book sync assistant read contact details from a new IP
// (48009), which the tool reports separately from write permission: a credential may be able to write while its reads
// are refused.
//
//	cd backend && go run ./cmd/wecomcheck                 # every configured secret
//	cd backend && go run ./cmd/wecomcheck -credential app
//	cd backend && go run ./cmd/wecomcheck -read-only
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/modules/wecom/client"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "wecomcheck: %v\n", err)
		os.Exit(2)
	}
	os.Exit(run(cfg.WeCom, os.Args[1:], os.Stdout, os.Stderr))
}

// credential is one secret to check, labelled by where it comes from.
type credential struct {
	label  string
	secret string
}

func run(wc config.WeComConfig, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("wecomcheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	baseURL := fs.String("base-url", "", "override the API base URL (default WECOM_API_BASE_URL, else the production endpoint)")
	readOnly := fs.Bool("read-only", false, "stop after the read checks; do not probe write permission")
	probeReads := fs.Bool("probe-reads", false, "list every directory read endpoint and what this credential answers (which reads a credential may make)")
	which := fs.String("credential", "", `which secret to check: "app", "contact" or "both"; default: every configured one`)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if wc.CorpID == "" {
		fmt.Fprintln(stderr, "wecomcheck: WECOM_CORP_ID 未设置（可直接写在环境变量里，或在 backend/ 下运行以读取 ../.env）")
		return 2
	}

	creds, err := chooseCredentials(wc, *which)
	if err != nil {
		fmt.Fprintf(stderr, "wecomcheck: %v\n", err)
		return 2
	}

	cfg := client.DefaultConfig()
	cfg.CorpID = wc.CorpID
	cfg.AgentID = wc.AgentID
	if *baseURL != "" {
		cfg.APIBaseURL = *baseURL
	} else if wc.APIBaseURL != "" {
		cfg.APIBaseURL = wc.APIBaseURL
	}

	var results []probeResult
	for _, c := range creds {
		results = append(results, probeCredential(cfg, c, *readOnly, *probeReads, stdout))
	}
	return report(results, *readOnly, stdout)
}

func chooseCredentials(wc config.WeComConfig, which string) ([]credential, error) {
	app := credential{label: "应用 secret（WECOM_SECRET）", secret: wc.Secret}
	contact := credential{label: "通讯录同步 secret（WECOM_CONTACTS_SECRET）", secret: wc.ContactSecret}
	usable := func(c credential) bool { return strings.TrimSpace(c.secret) != "" }

	switch which {
	case "app":
		if !usable(app) {
			return nil, errors.New("WECOM_SECRET 未设置")
		}
		return []credential{app}, nil
	case "contact":
		if !usable(contact) {
			return nil, errors.New("WECOM_CONTACTS_SECRET 未设置")
		}
		return []credential{contact}, nil
	case "", "both":
		var out []credential
		for _, c := range []credential{app, contact} {
			if usable(c) {
				out = append(out, c)
			}
		}
		if len(out) == 0 {
			return nil, errors.New("WECOM_SECRET 与 WECOM_CONTACTS_SECRET 都未设置")
		}
		return out, nil
	}
	return nil, fmt.Errorf(`-credential 只能是 app、contact 或 both，收到 %q`, which)
}

// probeResult is what one credential answered.
type probeResult struct {
	label string
	// tokenErr is the access_token failure; everything else is only meaningful when it is nil.
	tokenErr  error
	deptCount int
	deptErr   error
	members   string // what the sample department showed, or ""
	// writeErr is the answer to the write probe; nil with writable true means the probe proved write permission.
	writeErr error
	writable bool
	skipped  bool
}

func probeCredential(cfg *client.Config, c credential, readOnly, probeReads bool, out io.Writer) probeResult {
	r := probeResult{label: c.label}
	secretCfg := *cfg
	secretCfg.Secret = c.secret
	tm := client.NewTokenManager(&secretCfg, nil, zap.NewNop())
	cl := client.NewClient(&secretCfg, tm, zap.NewNop())

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	fmt.Fprintf(out, "%s  %s\n", c.label, mask(c.secret))
	if _, err := tm.GetToken(ctx); err != nil {
		r.tokenErr = err
		fmt.Fprintf(out, "  access_token  ✗  %s\n\n", describe(err))
		return r
	}
	fmt.Fprintln(out, "  access_token  ✓")

	if depts, err := cl.GetDepartmentList(ctx); err != nil {
		r.deptErr = err
		fmt.Fprintf(out, "  读通讯录      ✗  %s\n", describe(err))
	} else {
		r.deptCount = len(depts.Department)
		r.members = "（可见范围内没有部门）"
		if r.deptCount > 0 {
			if users, err := cl.GetDepartmentUsers(ctx, depts.Department[0].ID); err == nil {
				r.members = memberDetail(users.UserList)
			} else {
				r.members = fmt.Sprintf("%d 个部门；读成员失败：%s", r.deptCount, describe(err))
			}
		}
		fmt.Fprintf(out, "  读通讯录      ✓  %d 个部门；%s\n", r.deptCount, r.members)
	}

	if probeReads {
		probeReadMatrix(ctx, cl, out)
	}

	if readOnly {
		r.skipped = true
		fmt.Fprintln(out, "  写权限        -  已跳过（-read-only）")
		fmt.Fprintln(out)
		return r
	}

	probeID := "wecomcheck-" + randHex(12)
	err := cl.UpdateUser(ctx, &client.UpdateUserRequest{UserID: probeID, Name: "wecomcheck probe"})
	var apiErr *client.APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Code == 60111:
		r.writable = true
		fmt.Fprintln(out, "  写权限        ✓  update 返回 60111（成员不存在）：可以写，且没有改动任何成员")
	case err == nil:
		r.writeErr = fmt.Errorf("update 意外成功，请检查是否出现了成员 %s", probeID)
		fmt.Fprintf(out, "  写权限        ✗  %s\n", r.writeErr)
	default:
		r.writeErr = err
		fmt.Fprintf(out, "  写权限        ✗  %s\n", describe(err))
	}
	fmt.Fprintln(out)

	// A credential whose reads are refused may still be able to write; an empty visible range cannot.
	if r.writable && r.deptErr == nil && r.deptCount == 0 {
		r.writable = false
		r.writeErr = errors.New("可见范围里没有部门，成员无处可挂：先给应用设置可见范围")
	}
	return r
}

// readEndpoints are the directory reads this system makes. /user/get is asked for a member that does not exist: a
// credential that may read answers 60111 (member not found), one that may not answers 48009/48002/60020.
var readEndpoints = []struct {
	path             string
	label            string
	mayAnswerMissing bool // 60111 counts as "the call reached the member lookup"
}{
	{"/department/list", "部门列表", false},
	{"/user/simplelist?department_id=1", "部门成员（简略）", false},
	{"/user/list?department_id=1", "部门成员（详情）", false},
	{"/user/get?userid=wecomcheck-probe-missing", "成员详情（不存在的 id）", true},
}

// probeReadMatrix prints what one credential answers on each read endpoint. 48009 means WeCom refuses the
// address-book sync assistant to read from this IP at all (not only contact details); 60111 on the last line means
// the call was allowed and the member was simply not found.
func probeReadMatrix(ctx context.Context, cl *client.Client, out io.Writer) {
	fmt.Fprintln(out, "  读接口明细（48009 = 该 secret 无权从本 IP 读；60111 = 成员不存在，读权限本身通过）")
	for _, ep := range readEndpoints {
		var res map[string]any
		err := cl.Get(ctx, ep.path, &res)
		var apiErr *client.APIError
		status, detail := "✓", ""
		switch {
		case err == nil:
		case errors.As(err, &apiErr):
			detail = fmt.Sprintf("%d %s", apiErr.Code, apiErr.Msg)
			if !(ep.mayAnswerMissing && apiErr.Code == 60111) {
				status = "✗"
			} else {
				detail = "60111 成员不存在"
			}
		default:
			status, detail = "✗", err.Error()
		}
		fmt.Fprintf(out, "    %-38s %s %s\n", ep.path, status, detail)
	}
	fmt.Fprintln(out)
}

func report(results []probeResult, readOnly bool, out io.Writer) int {
	var writable []probeResult
	for _, r := range results {
		if r.writable {
			writable = append(writable, r)
		}
	}
	if len(writable) > 0 {
		fmt.Fprintf(out, "结论：可以推送员工——用 %s。\n", writable[0].label)
		fmt.Fprintln(out, "下一步：实现「预览 → 逐条确认 → 写入」，第一次写入仍会经过人工确认。")
		return 0
	}

	if readOnly {
		for _, r := range results {
			if r.tokenErr != nil || r.deptErr != nil {
				fmt.Fprintln(out, "结论：只读检查没有全部通过（见上）。")
				return 1
			}
		}
		fmt.Fprintln(out, "结论：只读检查通过；写权限没有探测（-read-only），不能据此认为可以推送。")
		return 0
	}

	fmt.Fprintln(out, "结论：还不能推送员工。")
	for _, r := range results {
		switch {
		case r.tokenErr != nil:
			fmt.Fprintf(out, "  · %s：token 获取失败，%s\n", r.label, describe(r.tokenErr))
		case r.writeErr != nil:
			fmt.Fprintf(out, "  · %s：%s\n", r.label, describe(r.writeErr))
		}
	}
	fmt.Fprintln(out, "按错误码处理：")
	fmt.Fprintln(out, "  · 48009  通讯录同步助手只能从「历史 IP」读取通讯录详情，新增 IP 一律被拒（企业微信 2022 年安全调整）。")
	fmt.Fprintln(out, "           这不影响写：若上面显示写权限已通过，可以直接用通讯录同步 secret 推送，读仍由应用 secret 负责。")
	fmt.Fprintln(out, "           需要读成员详情时，改用自建应用 + 通讯录编辑授权：应用管理 → 自建应用 → 通讯录 → 可编辑。")
	fmt.Fprintln(out, "  · 48002  应用 secret 没有该接口权限：在 应用管理 → 自建应用 → 通讯录 里给它「编辑」权限（通讯录编辑授权）。")
	fmt.Fprintln(out, "  · 60011  所选 secret 无权操作该成员/部门，或它不在应用可见范围内：把部门加进应用可见范围。")
	fmt.Fprintln(out, "  · 60020  调用来源 IP 不在可信 IP 列表：在应用/通讯录同步设置里加上服务器出口 IP。")
	fmt.Fprintln(out, "  · 40001 / 40013  WECOM_CORP_ID 或所选 secret 填错了。")
	return 1
}

// describe turns a WeCom failure into a line an operator can act on. The token endpoint returns a plain error message
// instead of an *APIError, so both shapes are parsed.
var wecomErrCode = regexp.MustCompile(`WeCom API error: (\d+)`)

func describe(err error) string {
	var apiErr *client.APIError
	code, msg := 0, ""
	switch {
	case errors.As(err, &apiErr):
		code, msg = apiErr.Code, apiErr.Msg
	default:
		m := wecomErrCode.FindStringSubmatch(err.Error())
		if m == nil {
			return err.Error()
		}
		code, _ = strconv.Atoi(m[1])
		msg = err.Error()
	}
	if hint := explain(code); hint != "" {
		return fmt.Sprintf("%d %s（%s）", code, msg, hint)
	}
	return fmt.Sprintf("%d %s", code, msg)
}

func explain(code int) string {
	switch code {
	case 40001, 40014, 42001:
		return "WECOM_CORP_ID 或所选 secret 不正确"
	case 40013:
		return "WECOM_CORP_ID 不正确"
	case 41001:
		return "缺少 access_token"
	case 48002:
		return "该 secret 无权调用此接口；应用 secret 需要在 应用管理 → 自建应用 → 通讯录 里获得「编辑」权限"
	case 48009:
		return "通讯录同步助手不能从新增 IP 读取通讯录详情（2022 年安全调整），读改用应用 secret，写不受影响"
	case 60011:
		return "无权操作该成员/部门，或它不在应用可见范围内"
	case 60020:
		return "调用来源 IP 不在可信 IP 列表"
	case 40003:
		return "userid 不合法"
	}
	return ""
}

// memberDetail reports what the sample member shows. Since 2022-06-20 a self-built app cannot read mobile, email and
// gender, and an empty value there is expected rather than a broken setup.
func memberDetail(users []client.UserResponse) string {
	if len(users) == 0 {
		return "该部门没有成员"
	}
	u := users[0]
	detail := fmt.Sprintf("示例成员 %s", u.UserID)
	if u.Mobile == "" && u.Email == "" {
		detail += "；手机号/邮箱为空（2022-06-20 后创建的应用读不到这些字段，属预期：本系统应作为来源）"
	}
	return detail
}

func mask(secret string) string {
	if len(secret) <= 4 {
		return "****"
	}
	return "****" + secret[len(secret)-4:]
}

func randHex(n int) string {
	b := make([]byte, (n+1)/2)
	if _, err := rand.Read(b); err != nil {
		return "000000000000"
	}
	return hex.EncodeToString(b)[:n]
}
