"""AI-generated narrative insight for the recruitment funnel report.

Ported from rims-bodao's routers/reports.py::ai_summary_stream, adapted to
DGT's per-job funnel data (get_recruitment_funnel_report) since DGT has no
equivalent of rims-bodao's ProjectTeam grouping - there is no cross-job team
dimension here, so the prompt and system message are reframed around
per-job funnel/conversion bottlenecks instead of team performance comparison.
"""
from __future__ import annotations

import json
import logging
import time
from typing import Iterator, Optional

from sqlalchemy.orm import Session

from app.config import get_settings
from app.models.schemas import RecruitmentFunnelReport
from app.services.report_service import ReportService

logger = logging.getLogger(__name__)

AI_SYSTEM_PROMPT = """你是一位资深的招聘运营顾问。基于提供的招聘漏斗数据（按岗位维度），给出一段 180-220 字的洞察总结，
结构必须是：
1. 一句话点出当前整体招聘的核心进展或主要瓶颈；
2. 用具体数字解释问题原因（哪个岗位的漏斗卡在哪一环转化率最低、招聘编制缺口最大等）；
3. 给出 3 条可执行的优化建议，**必须用 "1. ", "2. ", "3. " 编号**且每条 ≤30 字。

输出为纯文本，不要 Markdown，不要 JSON。"""


def _build_context(reports: list[RecruitmentFunnelReport]) -> dict:
    """Assemble the per-job funnel data into a compact JSON context for the prompt."""
    total_headcount = sum(r.headcount for r in reports)
    total_filled = sum(r.filled_count for r in reports)
    total_new = sum(r.candidates_new for r in reports)
    total_hired = sum(r.candidates_hired for r in reports)

    return {
        "total_jobs": len(reports),
        "total_headcount": total_headcount,
        "total_filled": total_filled,
        "total_new_resumes": total_new,
        "total_hired": total_hired,
        "jobs": [
            {
                "job_title": r.job_title,
                "department": r.department_name,
                "status": r.status,
                "headcount": r.headcount,
                "filled_count": r.filled_count,
                "candidates_new": r.candidates_new,
                "candidates_screening": r.candidates_screening,
                "candidates_interview": r.candidates_interview,
                "candidates_offered": r.candidates_offered,
                "candidates_hired": r.candidates_hired,
                "candidates_rejected": r.candidates_rejected,
                "conversion_rate_pct": r.conversion_rate,
            }
            for r in reports
        ],
    }


def _fallback_summary(context: dict) -> str:
    """Local heuristic summary used when no DEEPSEEK_API_KEY is configured or
    the AI call fails, so the UI still shows something plausible."""
    return (
        f"当前共有 {context['total_jobs']} 个招聘岗位，编制 {context['total_headcount']} 人，"
        f"已入职 {context['total_filled']} 人，累计入库简历 {context['total_new_resumes']} 份。"
        "由于未配置 AI_API_KEY，此处为本地兜底摘要：请关注转化率最低的岗位，排查是筛选标准还是面试环节的问题。"
        "1. 优先跟进高转化率岗位的候选人。2. 复盘低转化率岗位的JD与筛选标准。3. 加快offer发放节奏。"
    )


def _sse(event: dict) -> str:
    return f"data: {json.dumps(event, ensure_ascii=False)}\n\n"


def _stream_text(text: str, chunk_size: int = 4, delay_s: float = 0.025) -> Iterator[str]:
    """Chunk plain text into small pieces with a short delay between them, so
    both the AI path and the fallback path render with the same "typing"
    UX on the frontend."""
    for i in range(0, len(text), chunk_size):
        yield text[i : i + chunk_size]
        time.sleep(delay_s)


def recruitment_funnel_ai_summary_stream(
    db: Session,
    department_id: Optional[int] = None,
    status: Optional[str] = None,
) -> Iterator[str]:
    """SSE generator: streams an AI-written narrative insight over the
    recruitment funnel report data. Events: open / init / calling / delta / done / error.
    """
    settings = get_settings()

    service = ReportService(db)
    reports, total = service.get_recruitment_funnel_report(
        department_id=department_id, status=status, page=1, page_size=1000
    )
    context = _build_context(reports)

    yield _sse({"stage": "open", "total_jobs": total})
    yield _sse({"stage": "init", "msg": "整合招聘漏斗指标..."})

    if not settings.ai_api_key:
        yield _sse({"stage": "calling", "msg": "未配置 AI_API_KEY，使用本地兜底摘要"})
        for chunk in _stream_text(_fallback_summary(context)):
            yield _sse({"stage": "delta", "text": chunk})
        yield _sse({"stage": "done", "used_ai": False})
        return

    yield _sse({"stage": "calling", "msg": f"正在连接 AI · {settings.ai_model}"})
    try:
        from openai import OpenAI

        client = OpenAI(api_key=settings.ai_api_key, base_url=settings.ai_base_url)
        stream = client.chat.completions.create(
            model=settings.ai_model,
            messages=[
                {"role": "system", "content": AI_SYSTEM_PROMPT},
                {"role": "user", "content": f"以下是当前招聘漏斗数据（JSON）：\n{json.dumps(context, ensure_ascii=False, indent=2)}"},
            ],
            temperature=0.4,
            max_tokens=600,
            stream=True,
        )
        got_any = False
        for chunk in stream:
            if not chunk.choices:
                continue
            d = chunk.choices[0].delta
            if not d:
                continue
            # Thinking models (e.g. gemma4) emit text in reasoning_content before content
            text = d.content or getattr(d, 'reasoning_content', None)
            if text:
                got_any = True
                yield _sse({"stage": "delta", "text": text})

        if not got_any:
            yield _sse({"stage": "error", "msg": "模型未返回有效内容，使用本地兜底"})
            for chunk in _stream_text(_fallback_summary(context)):
                yield _sse({"stage": "delta", "text": chunk})
            yield _sse({"stage": "done", "used_ai": False})
            return

        yield _sse({"stage": "done", "used_ai": True})
    except Exception as e:
        logger.exception("AI 流式洞察异常：%s", e)
        yield _sse({"stage": "error", "msg": f"调用异常：{e}"})
        for chunk in _stream_text(_fallback_summary(context)):
            yield _sse({"stage": "delta", "text": chunk})
        yield _sse({"stage": "done", "used_ai": False})
