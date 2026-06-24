from typing import List, Optional, Dict, Any
from sqlalchemy.orm import Session
from sqlalchemy import text
from datetime import date, datetime
from app.models.schemas import (
    EmployeeAllocationReport,
    ProjectSummaryReport,
    DepartmentSummaryReport,
    RecruitmentFunnelReport,
    MonthlyTrendPoint,
    MonthlyTrendReport,
    DashboardStats,
)
import calendar


class ReportService:
    """Service for generating various reports."""

    def __init__(self, db: Session):
        self.db = db

    # Employee Allocation Report
    def get_employee_allocation_report(
        self,
        month: str,
        department_id: Optional[int] = None,
        employee_id: Optional[int] = None,
        page: int = 1,
        page_size: int = 20,
    ) -> tuple[List[EmployeeAllocationReport], int]:
        """Generate employee allocation report for a given month."""

        # Parse month
        year, mon = map(int, month.split("-"))
        month_start = date(year, mon, 1)
        month_end = date(year, mon, calendar.monthrange(year, mon)[1])

        # Build query - calculate allocation based on actual days in month
        query = """
            WITH monthly_calc AS (
                SELECT
                    a.employee_id,
                    a.project_id,
                    a.allocation_pct,
                    a.status,
                    a.join_date,
                    a.leave_date,
                    CASE
                        WHEN a.join_date > :month_end THEN 0
                        ELSE
                            (LEAST(COALESCE(a.leave_date, :month_end), :month_end)
                             - GREATEST(a.join_date, :month_start) + 1)
                    END as active_days
                FROM project_assignments a
                WHERE a.deleted_at IS NULL
                    AND a.join_date <= :month_end
                    AND (a.leave_date IS NULL OR a.leave_date >= :month_start)
            )
            SELECT
                e.id as employee_id,
                e.name as employee_name,
                e.employee_no,
                d.name as department_name,
                COALESCE((
                    SELECT SUM(mc.active_days * mc.allocation_pct / :days_in_month)
                    FROM monthly_calc mc
                    WHERE mc.employee_id = e.id
                ), 0) as total_allocation,
                (SELECT COUNT(DISTINCT mc.project_id) FROM monthly_calc mc WHERE mc.employee_id = e.id) as project_count,
                (
                    SELECT json_agg(json_build_object(
                        'project_id', p.id,
                        'project_name', p.name,
                        'allocation', ROUND(mc.active_days * mc.allocation_pct / :days_in_month)
                    ))
                    FROM monthly_calc mc
                    JOIN projects p ON mc.project_id = p.id
                    WHERE mc.employee_id = e.id
                ) as projects
            FROM employees e
            LEFT JOIN employee_departments ed ON ed.employee_id = e.id AND ed.is_primary = TRUE
            LEFT JOIN departments d ON ed.department_id = d.id
            WHERE e.deleted_at IS NULL AND e.status = 'active'
        """

        params = {
            "month_start": month_start,
            "month_end": month_end,
            "days_in_month": calendar.monthrange(year, mon)[1],
        }

        conditions = []
        if department_id:
            conditions.append("ed.department_id = :department_id")
            params["department_id"] = department_id
        if employee_id:
            conditions.append("e.id = :employee_id")
            params["employee_id"] = employee_id

        if conditions:
            query += " AND " + " AND ".join(conditions)

        query += " ORDER BY e.name"

        # Execute query
        result = self.db.execute(text(query), params)
        rows = result.fetchall()

        # Convert to models
        reports = []
        for row in rows:
            total_allocation = round(row[4] or 0)
            # Handle rounding issue: if total is 101% due to rounding, cap at 100%
            if total_allocation > 100:
                total_allocation = 100
            projects = row[6] or []
            report = EmployeeAllocationReport(
                employee_id=row[0],
                employee_name=row[1],
                employee_no=row[2],
                department_name=row[3],
                total_allocation=total_allocation,
                project_count=row[5] or 0,
                projects=projects,
                is_valid=total_allocation == 100,
                month=month,
            )
            reports.append(report)

        # Pagination
        total = len(reports)
        start = (page - 1) * page_size
        end = start + page_size
        reports = reports[start:end]

        return reports, total

    # Project Summary Report
    def get_project_summary_report(
        self,
        status: Optional[str] = None,
        client_id: Optional[int] = None,
        owner_id: Optional[int] = None,
        page: int = 1,
        page_size: int = 20,
    ) -> tuple[List[ProjectSummaryReport], int]:
        """Generate project summary report."""

        query = """
            SELECT
                p.id as project_id,
                p.name as project_name,
                p.code as project_code,
                c.name as client_name,
                p.status,
                p.phase,
                e.name as owner_name,
                p.start_date,
                p.end_date,
                p.contract_amount,
                COUNT(DISTINCT a.employee_id) as employee_count,
                COALESCE(SUM(a.allocation_pct), 0) as total_allocation
            FROM projects p
            LEFT JOIN clients c ON p.client_id = c.id
            LEFT JOIN employees e ON p.owner_id = e.id
            LEFT JOIN project_assignments a ON a.project_id = p.id AND a.status = 'active' AND a.deleted_at IS NULL
            WHERE p.deleted_at IS NULL
        """

        conditions = []
        params = {}
        if status:
            conditions.append("p.status = :status")
            params["status"] = status
        if client_id:
            conditions.append("p.client_id = :client_id")
            params["client_id"] = client_id
        if owner_id:
            conditions.append("p.owner_id = :owner_id")
            params["owner_id"] = owner_id

        if conditions:
            query += " AND " + " AND ".join(conditions)

        query += """
            GROUP BY p.id, p.name, p.code, c.name, p.status, p.phase, e.name, p.start_date, p.end_date, p.contract_amount
            ORDER BY p.name
        """

        result = self.db.execute(text(query), params)
        rows = result.fetchall()

        reports = []
        for row in rows:
            report = ProjectSummaryReport(
                project_id=row[0],
                project_name=row[1],
                project_code=row[2],
                client_name=row[3],
                status=row[4],
                phase=row[5],
                owner_name=row[6],
                start_date=row[7],
                end_date=row[8],
                contract_amount=float(row[9]) if row[9] else None,
                employee_count=row[10] or 0,
                total_allocation=row[11] or 0,
            )
            reports.append(report)

        total = len(reports)
        start = (page - 1) * page_size
        end = start + page_size
        reports = reports[start:end]

        return reports, total

    # Department Summary Report
    def get_department_summary_report(
        self, page: int = 1, page_size: int = 20
    ) -> tuple[List[DepartmentSummaryReport], int]:
        """Generate department summary report."""

        query = """
            SELECT
                d.id as department_id,
                d.name as department_name,
                d.parent_id as parent_id,
                d.sort_order as sort_order,
                COUNT(DISTINCT ed.employee_id) as employee_count,
                COUNT(DISTINCT CASE WHEN p.status = 'active' THEN p.id END) as active_project_count,
                COALESCE(SUM(a.allocation_pct), 0) as total_allocation,
                CASE WHEN COUNT(ed.employee_id) > 0 THEN COALESCE(SUM(a.allocation_pct), 0) / COUNT(ed.employee_id) ELSE 0 END as avg_allocation
            FROM departments d
            LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
            LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
            LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
            LEFT JOIN projects p ON a.project_id = p.id
            WHERE d.deleted_at IS NULL
            GROUP BY d.id, d.name, d.parent_id, d.sort_order
            ORDER BY d.sort_order, d.name
        """

        result = self.db.execute(text(query))
        rows = result.fetchall()

        all_reports = []
        by_parent: Dict[Optional[int], List[DepartmentSummaryReport]] = {}
        for row in rows:
            report = DepartmentSummaryReport(
                department_id=row[0],
                department_name=row[1],
                employee_count=row[4] or 0,
                active_project_count=row[5] or 0,
                total_allocation=row[6] or 0,
                avg_allocation=float(row[7] or 0),
            )
            all_reports.append(report)
            by_parent.setdefault(row[2], []).append(report)

        reports = []
        seen_ids = set()

        def append_children(parent_id: Optional[int], depth: int) -> None:
            for report in by_parent.get(parent_id, []):
                report.depth = depth
                reports.append(report)
                seen_ids.add(report.department_id)
                append_children(report.department_id, depth + 1)

        append_children(None, 0)

        for report in all_reports:
            if report.department_id not in seen_ids:
                report.depth = 0
                reports.append(report)
                seen_ids.add(report.department_id)
                append_children(report.department_id, 1)

        total = len(reports)
        start = (page - 1) * page_size
        end = start + page_size
        reports = reports[start:end]

        return reports, total

    # Recruitment Funnel Report
    def get_recruitment_funnel_report(
        self,
        department_id: Optional[int] = None,
        status: Optional[str] = None,
        page: int = 1,
        page_size: int = 20,
    ) -> tuple[List[RecruitmentFunnelReport], int]:
        """Generate recruitment funnel report."""

        query = """
            SELECT
                j.id as job_id,
                j.title as job_title,
                d.name as department_name,
                j.status,
                j.headcount,
                j.filled_count,
                COUNT(DISTINCT CASE WHEN c.status = 'resume_uploaded' THEN c.id END) as candidates_new,
                COUNT(DISTINCT CASE WHEN c.status = 'screening' THEN c.id END) as candidates_screening,
                COUNT(DISTINCT CASE WHEN c.status IN ('hr_intview', 'internal_intview', 'project_intview') THEN c.id END) as candidates_interview,
                COUNT(DISTINCT CASE WHEN c.status = 'offer' THEN c.id END) as candidates_offered,
                COUNT(DISTINCT CASE WHEN c.status = 'hired' THEN c.id END) as candidates_hired,
                COUNT(DISTINCT CASE WHEN c.status = 'rejected' THEN c.id END) as candidates_rejected
            FROM jobs j
            LEFT JOIN departments d ON j.department_id = d.id
            LEFT JOIN applications a ON a.job_id = j.id AND a.deleted_at IS NULL
            LEFT JOIN candidates c ON a.candidate_id = c.id AND c.deleted_at IS NULL
            WHERE j.deleted_at IS NULL
        """

        conditions = []
        params = {}
        if department_id:
            conditions.append("j.department_id = :department_id")
            params["department_id"] = department_id
        if status:
            conditions.append("j.status = :status")
            params["status"] = status

        if conditions:
            query += " AND " + " AND ".join(conditions)

        query += """
            GROUP BY j.id, j.title, d.name, j.status, j.headcount, j.filled_count
            ORDER BY MAX(j.created_at) DESC
        """

        result = self.db.execute(text(query), params)
        rows = result.fetchall()

        reports = []
        for row in rows:
            hired = row[10] or 0
            new = row[6] or 0
            conversion_rate = (hired / new * 100) if new > 0 else 0

            report = RecruitmentFunnelReport(
                job_id=row[0],
                job_title=row[1],
                department_name=row[2],
                status=row[3],
                headcount=row[4],
                filled_count=row[5] or 0,
                candidates_new=new,
                candidates_screening=row[7] or 0,
                candidates_interview=row[8] or 0,
                candidates_offered=row[9] or 0,
                candidates_hired=hired,
                candidates_rejected=row[11] or 0,
                conversion_rate=round(conversion_rate, 2),
            )
            reports.append(report)

        total = len(reports)
        start = (page - 1) * page_size
        end = start + page_size
        reports = reports[start:end]

        return reports, total

    # Monthly Trend Report
    def get_monthly_trend(
        self,
        metric: str,
        start_month: str,
        end_month: str,
    ) -> MonthlyTrendReport:
        """Generate monthly trend report for a metric."""

        # Parse months
        start_year, start_mon = map(int, start_month.split("-"))
        end_year, end_mon = map(int, end_month.split("-"))

        # Generate month list
        months = []
        current_year, current_mon = start_year, start_mon
        while (current_year, current_mon) <= (end_year, end_mon):
            months.append(f"{current_year}-{current_mon:02d}")
            current_mon += 1
            if current_mon > 12:
                current_mon = 1
                current_year += 1

        data = []
        total = 0

        for month in months:
            value = self._get_metric_value(metric, month)
            data.append(MonthlyTrendPoint(
                month=month,
                value=value,
            ))
            total += value

        average = total / len(data) if data else 0

        # Determine trend
        if len(data) >= 2:
            recent = data[-1].value
            previous = data[-2].value
            if recent > previous * 1.05:
                trend = "up"
            elif recent < previous * 0.95:
                trend = "down"
            else:
                trend = "stable"
        else:
            trend = "stable"

        return MonthlyTrendReport(
            metric=metric,
            data=data,
            total=total,
            average=round(average, 2),
            trend=trend,
        )

    def _get_metric_value(self, metric: str, month: str) -> float:
        """Get value for a specific metric and month."""
        year, mon = map(int, month.split("-"))
        month_start = date(year, mon, 1)
        month_end = date(year, mon, calendar.monthrange(year, mon)[1])

        queries = {
            "active_employees": """
                SELECT COUNT(*) FROM employees
                WHERE deleted_at IS NULL AND status = 'active'
            """,
            "active_projects": """
                SELECT COUNT(*) FROM projects
                WHERE deleted_at IS NULL AND status = 'active'
            """,
            "new_candidates": """
                SELECT COUNT(*) FROM candidates
                WHERE deleted_at IS NULL AND created_at >= :month_start AND created_at <= :month_end
            """,
            "hired_count": """
                SELECT COUNT(*) FROM candidates
                WHERE deleted_at IS NULL AND status = 'hired'
                AND updated_at >= :month_start AND updated_at <= :month_end
            """,
            "allocation_issues": """
                SELECT COUNT(*) FROM employees e
                LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
                WHERE e.deleted_at IS NULL AND e.status = 'active'
                GROUP BY e.id
                HAVING COALESCE(SUM(a.allocation_pct), 0) != 100
            """,
        }

        query = queries.get(metric)
        if not query:
            return 0

        params = {}
        if ":month_start" in query or ":month_end" in query:
            params = {"month_start": month_start, "month_end": month_end}

        result = self.db.execute(text(query), params)
        row = result.fetchone()

        if metric == "allocation_issues":
            # Count groups with issues
            return float(result.rowcount)

        return float(row[0] if row else 0)

    # Dashboard Stats
    def get_dashboard_stats(self) -> DashboardStats:
        """Get dashboard statistics."""

        stats_queries = {
            "total_employees": "SELECT COUNT(*) FROM employees WHERE deleted_at IS NULL",
            "active_employees": "SELECT COUNT(*) FROM employees WHERE deleted_at IS NULL AND status = 'active'",
            "total_projects": "SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL",
            "active_projects": "SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active'",
            "total_clients": "SELECT COUNT(*) FROM clients WHERE deleted_at IS NULL",
            "open_positions": "SELECT COUNT(*) FROM jobs WHERE deleted_at IS NULL AND status = 'open'",
            "pending_approvals": "SELECT COUNT(*) FROM approval_instances WHERE approval_status = 'pending'",
        }

        stats = {}
        for key, query in stats_queries.items():
            result = self.db.execute(text(query))
            stats[key] = result.fetchone()[0] or 0

        # Allocation issues count
        issues_query = """
            SELECT COUNT(DISTINCT e.id) FROM employees e
            LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
            WHERE e.deleted_at IS NULL AND e.status = 'active'
            GROUP BY e.id
            HAVING COALESCE(SUM(a.allocation_pct), 0) != 100
        """
        result = self.db.execute(text(issues_query))
        stats["allocation_issues"] = len(result.fetchall())

        return DashboardStats(**stats)

    # Chart data for dashboard
    def get_allocation_summary(self) -> List[Dict[str, Any]]:
        """Get allocation summary by department."""
        query = """
            SELECT
                d.name as department_name,
                COUNT(DISTINCT ed.employee_id) as employee_count,
                COALESCE(SUM(a.allocation_pct), 0) as total_allocation
            FROM departments d
            LEFT JOIN employee_departments ed ON ed.department_id = d.id AND ed.is_primary = TRUE
            LEFT JOIN employees e ON e.id = ed.employee_id AND e.deleted_at IS NULL AND e.status = 'active'
            LEFT JOIN project_assignments a ON a.employee_id = e.id AND a.status = 'active' AND a.deleted_at IS NULL
            WHERE d.deleted_at IS NULL
            GROUP BY d.id, d.name
            ORDER BY employee_count DESC
            LIMIT 10
        """
        result = self.db.execute(text(query))
        return [
            {
                "name": row[0],
                "employee_count": row[1] or 0,
                "avg_allocation": round(float(row[2] or 0) / max(row[1] or 1, 1), 2),
            }
            for row in result.fetchall()
        ]

    def get_project_status_distribution(self) -> List[Dict[str, Any]]:
        """Get project status distribution."""
        query = """
            SELECT status, COUNT(*) as count
            FROM projects
            WHERE deleted_at IS NULL
            GROUP BY status
        """
        result = self.db.execute(text(query))
        return [
            {
                "status": row[0],
                "count": row[1] or 0,
            }
            for row in result.fetchall()
        ]

    def get_recruitment_pipeline(self) -> List[Dict[str, Any]]:
        """Get recruitment pipeline summary."""
        query = """
            SELECT status, COUNT(*) as count
            FROM candidates
            WHERE deleted_at IS NULL
            GROUP BY status
        """
        result = self.db.execute(text(query))
        return [
            {
                "status": row[0],
                "count": row[1] or 0,
            }
            for row in result.fetchall()
        ]