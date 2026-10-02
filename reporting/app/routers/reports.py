from fastapi import APIRouter, Depends, Query, HTTPException
from fastapi.responses import FileResponse, StreamingResponse
from sqlalchemy.orm import Session
from typing import Optional
import os

from app.auth import get_current_user, require_permission
from app.config import get_settings
from app.database import get_db
from app.models.schemas import (
    EmployeeAllocationReportResponse,
    EmployeeAllocationReport,
    ProjectSummaryReportResponse,
    ProjectSummaryReport,
    DepartmentSummaryReportResponse,
    DepartmentSummaryReport,
    RecruitmentFunnelReportResponse,
    RecruitmentFunnelReport,
    MonthlyTrendReport,
    DashboardResponse,
    DashboardStats,
    ExportRequest,
    ExportResponse,
)
from app.services.report_service import ReportService
from app.services.export_service import ExportService
from app.services.ai_insight_service import recruitment_funnel_ai_summary_stream

# Every report endpoint requires a valid access token (router-level), plus a
# per-endpoint permission check. The dashboard figures back the home page
# (menu:dashboard, granted to every role incl. "employee"); the full reports
# require menu:reports (admin/hr/manager/project_manager per the migrations).
router = APIRouter(prefix="/reports", tags=["reports"], dependencies=[Depends(get_current_user)])

REPORTS_ACCESS = Depends(require_permission("menu:reports"))
DASHBOARD_ACCESS = Depends(require_permission("menu:dashboard", "menu:reports"))


@router.get("/dashboard", response_model=DashboardResponse, dependencies=[DASHBOARD_ACCESS])
def get_dashboard(db: Session = Depends(get_db)):
    """Get dashboard statistics and summary data."""
    service = ReportService(db)

    stats = service.get_dashboard_stats()
    allocation_summary = service.get_allocation_summary()
    project_status = service.get_project_status_distribution()
    recruitment_pipeline = service.get_recruitment_pipeline()

    return DashboardResponse(
        stats=stats,
        allocation_summary=allocation_summary,
        project_status_distribution=project_status,
        recruitment_pipeline=recruitment_pipeline,
    )


@router.get("/employee-allocation", response_model=EmployeeAllocationReportResponse, dependencies=[REPORTS_ACCESS])
def get_employee_allocation_report(
    month: str = Query(..., description="Month in YYYY-MM format"),
    department_id: Optional[int] = None,
    employee_id: Optional[int] = None,
    page: int = Query(1, ge=1),
    page_size: int = Query(20, ge=1, le=100),
    db: Session = Depends(get_db),
):
    """Get employee allocation report for a specific month."""
    service = ReportService(db)

    reports, total = service.get_employee_allocation_report(
        month=month,
        department_id=department_id,
        employee_id=employee_id,
        page=page,
        page_size=page_size,
    )

    total_pages = (total + page_size - 1) // page_size

    return EmployeeAllocationReportResponse(
        items=reports,
        total=total,
        page=page,
        page_size=page_size,
        total_pages=total_pages,
    )


@router.get("/project-summary", response_model=ProjectSummaryReportResponse, dependencies=[REPORTS_ACCESS])
def get_project_summary_report(
    status: Optional[str] = None,
    client_id: Optional[int] = None,
    owner_id: Optional[int] = None,
    page: int = Query(1, ge=1),
    page_size: int = Query(20, ge=1, le=100),
    db: Session = Depends(get_db),
):
    """Get project summary report."""
    service = ReportService(db)

    reports, total = service.get_project_summary_report(
        status=status,
        client_id=client_id,
        owner_id=owner_id,
        page=page,
        page_size=page_size,
    )

    total_pages = (total + page_size - 1) // page_size

    return ProjectSummaryReportResponse(
        items=reports,
        total=total,
        page=page,
        page_size=page_size,
        total_pages=total_pages,
    )


@router.get("/department-summary", response_model=DepartmentSummaryReportResponse, dependencies=[REPORTS_ACCESS])
def get_department_summary_report(
    page: int = Query(1, ge=1),
    page_size: int = Query(20, ge=1, le=100),
    db: Session = Depends(get_db),
):
    """Get department summary report."""
    service = ReportService(db)

    reports, total = service.get_department_summary_report(
        page=page,
        page_size=page_size,
    )

    total_pages = (total + page_size - 1) // page_size

    return DepartmentSummaryReportResponse(
        items=reports,
        total=total,
        page=page,
        page_size=page_size,
        total_pages=total_pages,
    )


@router.get("/recruitment-funnel", response_model=RecruitmentFunnelReportResponse, dependencies=[REPORTS_ACCESS])
def get_recruitment_funnel_report(
    department_id: Optional[int] = None,
    status: Optional[str] = None,
    page: int = Query(1, ge=1),
    page_size: int = Query(20, ge=1, le=100),
    db: Session = Depends(get_db),
):
    """Get recruitment funnel report."""
    service = ReportService(db)

    reports, total = service.get_recruitment_funnel_report(
        department_id=department_id,
        status=status,
        page=page,
        page_size=page_size,
    )

    total_pages = (total + page_size - 1) // page_size

    return RecruitmentFunnelReportResponse(
        items=reports,
        total=total,
        page=page,
        page_size=page_size,
        total_pages=total_pages,
    )


@router.get("/recruitment-funnel/ai-summary-stream", dependencies=[REPORTS_ACCESS])
def get_recruitment_funnel_ai_summary_stream(
    department_id: Optional[int] = None,
    status: Optional[str] = None,
    db: Session = Depends(get_db),
):
    """Stream an AI-written narrative insight over the recruitment funnel
    report data (SSE). Events: open / init / calling / delta / done / error."""
    return StreamingResponse(
        recruitment_funnel_ai_summary_stream(db, department_id=department_id, status=status),
        media_type="text/event-stream",
        headers={
            "Cache-Control": "no-cache, no-transform",
            "X-Accel-Buffering": "no",
            "Connection": "keep-alive",
        },
    )


@router.get("/monthly-trend", response_model=MonthlyTrendReport, dependencies=[DASHBOARD_ACCESS])
def get_monthly_trend(
    metric: str = Query(..., description="Metric name: active_employees, active_projects, new_candidates, hired_count, allocation_issues"),
    start_month: str = Query(..., description="Start month in YYYY-MM format"),
    end_month: str = Query(..., description="End month in YYYY-MM format"),
    db: Session = Depends(get_db),
):
    """Get monthly trend report for a specific metric."""
    service = ReportService(db)

    return service.get_monthly_trend(
        metric=metric,
        start_month=start_month,
        end_month=end_month,
    )


@router.post("/export", response_model=ExportResponse, dependencies=[REPORTS_ACCESS])
def export_report(
    request: ExportRequest,
    db: Session = Depends(get_db),
):
    """Export report to file (xlsx or csv)."""
    report_service = ReportService(db)
    export_service = ExportService()

    # Get report data based on type
    report_type = request.report_type
    filters = request.filters

    if report_type == "employee_allocation":
        data, _ = report_service.get_employee_allocation_report(
            month=filters.get("month"),
            department_id=filters.get("department_id"),
            employee_id=filters.get("employee_id"),
            page=1,
            page_size=1000,
        )
    elif report_type == "project_summary":
        data, _ = report_service.get_project_summary_report(
            status=filters.get("status"),
            client_id=filters.get("client_id"),
            owner_id=filters.get("owner_id"),
            page=1,
            page_size=1000,
        )
    elif report_type == "department_summary":
        data, _ = report_service.get_department_summary_report(
            page=1,
            page_size=1000,
        )
    elif report_type == "recruitment_funnel":
        data, _ = report_service.get_recruitment_funnel_report(
            department_id=filters.get("department_id"),
            status=filters.get("status"),
            page=1,
            page_size=1000,
        )
    elif report_type == "monthly_trend":
        data = report_service.get_monthly_trend(
            metric=filters.get("metric", "active_employees"),
            start_month=filters.get("start_month"),
            end_month=filters.get("end_month"),
        )
    else:
        raise HTTPException(status_code=400, detail=f"Unknown report type: {report_type}")

    # Export to requested format
    if request.format == "xlsx":
        return export_service.export_to_xlsx(
            data=data,
            report_type=report_type,
            include_charts=request.include_charts,
        )
    elif request.format == "csv":
        return export_service.export_to_csv(
            data=data,
            report_type=report_type,
        )
    else:
        raise HTTPException(status_code=400, detail=f"Unsupported export format: {request.format}")


@router.get("/download", dependencies=[REPORTS_ACCESS])
def download_report(path: str = Query(..., description="File path to download")):
    """Download exported report file."""
    # Only serve files from the export directory — `path` is client-supplied.
    export_dir = os.path.realpath(get_settings().export_dir)
    real_path = os.path.realpath(path)
    if os.path.commonpath([real_path, export_dir]) != export_dir or not os.path.isfile(real_path):
        raise HTTPException(status_code=404, detail="File not found")
    path = real_path

    filename = os.path.basename(path)
    return FileResponse(
        path=path,
        filename=filename,
        media_type="application/octet-stream",
    )