package report

import (
	"fmt"
	"strings"
)

// The summary an insight falls back to when there is no AI to write it (no API key, or a call that failed or came back
// empty or cut off). It is made by code from the same context the model would have been given, so it says
// something about this period: the numbers, the level of the funnel that lost the most people, the signals and the
// jobs the rules found, and suggestions that follow from them. rims' fallback was one fixed paragraph.

var stageNames = map[string]string{StageIntake: "简历入库", StageInterview: "进入面试", StageOffer: "待录用", StageOnboarded: "成功入职"}

// fallbackSummary writes the summary.
func fallbackSummary(c *insightContext) string {
	span := "本周"
	if c.Period == PeriodMonthly {
		span = "本月"
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("%s共入库 %d 份简历，最终入职 %d 人。", span, c.TotalNewResumes, c.Onboarded))

	weakest := ""
	if len(c.Funnel) == 4 && c.Funnel[0].Count > 0 {
		parts = append(parts, fmt.Sprintf("漏斗各环节：简历入库 %d、进入面试 %d、待录用 %d、成功入职 %d。", c.Funnel[0].Count, c.Funnel[1].Count, c.Funnel[2].Count, c.Funnel[3].Count))
		most := 0
		for _, f := range c.Funnel[1:] {
			if f.Lost > most {
				most, weakest = f.Lost, f.Stage
			}
		}
		if weakest != "" {
			for _, f := range c.Funnel {
				if f.Stage == weakest {
					parts = append(parts, fmt.Sprintf("流失最多的一环是「%s」，上一环节有 %s%% 的人没有走到这里（%d 人）。", stageNames[f.Stage], trimFloat(f.LostPct), f.Lost))
				}
			}
		}
	}
	for _, s := range c.Signals {
		parts = append(parts, "需要留意："+signalSentence(s)+"。")
	}
	if len(c.JobsNeedingAttention) > 0 {
		var jobs []string
		for i, j := range c.JobsNeedingAttention {
			if i == 3 {
				break
			}
			var phrases []string
			for _, f := range j.Flags {
				phrases = append(phrases, flagPhrases[f])
			}
			jobs = append(jobs, fmt.Sprintf("%s（%s，%s）", j.Job, j.ProjectTeam, strings.Join(phrases, "、")))
		}
		parts = append(parts, "最需要关注的职位："+strings.Join(jobs, "；")+"。")
	}

	return strings.Join(parts, "") + "\n1. " + suggestionForFunnel(weakest, c.TotalNewResumes) + "\n2. " + suggestionForFacts(c) + "\n3. 每周复盘淘汰原因，及时调整职位要求。"
}

func suggestionForFunnel(weakest string, intake int) string {
	switch {
	case intake == 0:
		return "先补充简历来源，保证有足够的简历入库。"
	case weakest == StageInterview:
		return "复盘简历筛选标准，缩短约面的时间。"
	case weakest == StageOffer:
		return "对齐面试评价标准，推动通过者尽快进入录用。"
	case weakest == StageOnboarded:
		return "跟进已发 Offer 的候选人，了解未入职的原因。"
	}
	return "保持当前节奏，继续跟进在手候选人。"
}

func suggestionForFacts(c *insightContext) string {
	if len(c.Signals) > 0 {
		switch c.Signals[0].Code {
		case SignalInterviewPassLow:
			return "与面试官对齐通过标准，抽查未通过的评价。"
		case SignalNoShowHigh:
			return "面试前一天再次确认，减少爽约。"
		case SignalOfferAcceptLow:
			return "复盘被拒 Offer 的原因，核对薪资与竞争对手。"
		case SignalIntakeDrop:
			return "检查招聘渠道，增加简历来源。"
		}
	}
	if len(c.JobsNeedingAttention) > 0 {
		return "优先处理被标记的职位，清理积压和停滞的候选人。"
	}
	return "继续跟进在手候选人，按时推进面试与 Offer。"
}
