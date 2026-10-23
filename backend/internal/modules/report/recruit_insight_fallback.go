package report

import (
	"fmt"
	"strings"
)

// The summary an insight falls back to when there is no AI to write it (no API key, or a call that failed or came back
// empty or cut off). It is made by code from the same context the model would have been given, so it says
// something about this period: the numbers, the level of the funnel that lost the most people, the signals and the
// jobs the rules found, and suggestions that follow from them. rims' fallback was one fixed paragraph. It is written
// in the language of the request (zh or en); the numbers are the same in both, so the check of the numbers does not
// depend on the language.

// fallbackWords is the wording of the summary in one language. The format strings take the numbers in the order the
// Chinese sentence has them; the English ones are written to fit.
type fallbackWords struct {
	week, month string
	totals      func(span string, intake, hired int) string
	funnel      string // the four counts
	weakest     string // stage, lost percent, lost people
	attention   string // prefix of a signal
	jobsPrefix  string
	jobFmt      string // job, team, flags
	flagSep     string
	jobSep      string
	join        string // between the sentences
	closing     string // the third suggestion, always the same
	stage       map[string]string
}

var fallbackByLang = map[string]fallbackWords{
	langZH: {
		week: "本周", month: "本月",
		totals: func(span string, intake, hired int) string {
			return fmt.Sprintf("%s共入库 %d 份简历，最终入职 %d 人。", span, intake, hired)
		},
		funnel:     "漏斗各环节：简历入库 %d、进入面试 %d、待录用 %d、成功入职 %d。",
		weakest:    "流失最多的一环是「%s」，上一环节有 %s%% 的人没有走到这里（%d 人）。",
		attention:  "需要留意：",
		jobsPrefix: "最需要关注的职位：",
		jobFmt:     "%s（%s，%s）", flagSep: "、", jobSep: "；", join: "",
		closing: "每周复盘淘汰原因，及时调整职位要求。",
		stage:   map[string]string{StageIntake: "简历入库", StageInterview: "进入面试", StageOffer: "待录用", StageOnboarded: "成功入职"},
	},
	langEN: {
		week: "This week", month: "This month",
		totals: func(span string, intake, hired int) string {
			noun := "resumes"
			if intake == 1 {
				noun = "resume"
			}
			return fmt.Sprintf("%s: %d %s came in and %d hired.", span, intake, noun, hired)
		},
		funnel:     "Funnel: resumes in %d, interviews %d, offers pending %d, hired %d.",
		weakest:    "The stage that lost the most is \"%s\": %s%% of the people from the previous stage did not get here (%d).",
		attention:  "Needs attention: ",
		jobsPrefix: "Jobs that need attention most: ",
		jobFmt:     "%s (%s, %s)", flagSep: ", ", jobSep: "; ", join: " ",
		closing: "Review the reasons for rejection every week and adjust the job requirements in time.",
		stage:   map[string]string{StageIntake: "Resume intake", StageInterview: "Interviews", StageOffer: "Offers pending", StageOnboarded: "Hired"},
	},
}

// fallbackSummary writes the summary.
func fallbackSummary(c *insightContext, lang string) string {
	w := fallbackByLang[lang]
	span := w.week
	if c.Period == PeriodMonthly {
		span = w.month
	}
	var parts []string
	parts = append(parts, w.totals(span, c.TotalNewResumes, c.Onboarded))

	weakest := ""
	if len(c.Funnel) == 4 && c.Funnel[0].Count > 0 {
		parts = append(parts, fmt.Sprintf(w.funnel, c.Funnel[0].Count, c.Funnel[1].Count, c.Funnel[2].Count, c.Funnel[3].Count))
		most := 0
		for _, f := range c.Funnel[1:] {
			if f.Lost > most {
				most, weakest = f.Lost, f.Stage
			}
		}
		if weakest != "" {
			for _, f := range c.Funnel {
				if f.Stage == weakest {
					parts = append(parts, fmt.Sprintf(w.weakest, w.stage[f.Stage], trimFloat(f.LostPct), f.Lost))
				}
			}
		}
	}
	for _, s := range c.Signals {
		parts = append(parts, w.attention+signalSentence(s, lang)+sentenceEnd(lang))
	}
	if len(c.JobsNeedingAttention) > 0 {
		var jobs []string
		for i, j := range c.JobsNeedingAttention {
			if i == 3 {
				break
			}
			var phrases []string
			for _, f := range j.Flags {
				phrases = append(phrases, flagPhrase(f, lang))
			}
			jobs = append(jobs, fmt.Sprintf(w.jobFmt, j.Job, j.ProjectTeam, strings.Join(phrases, w.flagSep)))
		}
		parts = append(parts, w.jobsPrefix+strings.Join(jobs, w.jobSep)+sentenceEnd(lang))
	}

	return strings.Join(parts, w.join) + "\n1. " + suggestionForFunnel(weakest, c.TotalNewResumes, lang) + "\n2. " + suggestionForFacts(c, lang) + "\n3. " + w.closing
}

func sentenceEnd(lang string) string {
	if lang == langEN {
		return "."
	}
	return "。"
}

var funnelSuggestions = map[string]map[string]string{
	langZH: {
		"empty":        "先补充简历来源，保证有足够的简历入库。",
		StageInterview: "复盘简历筛选标准，缩短约面的时间。",
		StageOffer:     "对齐面试评价标准，推动通过者尽快进入录用。",
		StageOnboarded: "跟进已发 Offer 的候选人，了解未入职的原因。",
		"":             "保持当前节奏，继续跟进在手候选人。",
	},
	langEN: {
		"empty":        "Add resume sources first so that enough resumes come in.",
		StageInterview: "Review the resume screening criteria and shorten the time to schedule interviews.",
		StageOffer:     "Align the interview evaluation standards and move the people who pass to offers sooner.",
		StageOnboarded: "Follow up with the candidates who got an offer to learn why they have not joined.",
		"":             "Keep the current pace and keep following up with the candidates in hand.",
	},
}

func suggestionForFunnel(weakest string, intake int, lang string) string {
	s := funnelSuggestions[lang]
	switch {
	case intake == 0:
		return s["empty"]
	case weakest == StageInterview, weakest == StageOffer, weakest == StageOnboarded:
		return s[weakest]
	}
	return s[""]
}

var factSuggestions = map[string]map[string]string{
	langZH: {
		SignalInterviewPassLow: "与面试官对齐通过标准，抽查未通过的评价。",
		SignalNoShowHigh:       "面试前一天再次确认，减少爽约。",
		SignalOfferAcceptLow:   "复盘被拒 Offer 的原因，核对薪资与竞争对手。",
		SignalIntakeDrop:       "检查招聘渠道，增加简历来源。",
		"jobs":                 "优先处理被标记的职位，清理积压和停滞的候选人。",
		"":                     "继续跟进在手候选人，按时推进面试与 Offer。",
	},
	langEN: {
		SignalInterviewPassLow: "Align the pass standard with the interviewers and spot-check the evaluations of those who did not pass.",
		SignalNoShowHigh:       "Confirm again the day before the interview to reduce no-shows.",
		SignalOfferAcceptLow:   "Review why offers were declined and check the pay against competitors.",
		SignalIntakeDrop:       "Check the recruiting channels and add resume sources.",
		"jobs":                 "Handle the flagged jobs first and clear the backlog and the stalled candidates.",
		"":                     "Keep following up with the candidates in hand and move interviews and offers on time.",
	},
}

func suggestionForFacts(c *insightContext, lang string) string {
	s := factSuggestions[lang]
	if len(c.Signals) > 0 {
		if text, ok := s[c.Signals[0].Code]; ok {
			return text
		}
	}
	if len(c.JobsNeedingAttention) > 0 {
		return s["jobs"]
	}
	return s[""]
}
