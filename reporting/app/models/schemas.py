from datetime import datetime, date
from typing import Optional, List, Any, Dict
from pydantic import BaseModel, Field


# Base response models
class BaseResponse(BaseModel):
    success: bool = True
    message: Optional[str] = None


class PaginationParams(BaseModel):
    page: int = Field(default=1, ge=1)
    page_size: int = Field(default=20, ge=1, le=100)

    @property
    def offset(self) -> int:
        return (self.page - 1) * self.page_size


class PaginatedResponse(BaseResponse):
    total: int
    page: int
    page_size: int
    total_pages: int


# Date range filter
class DateRangeFilter(BaseModel):
    start_date: date
    end_date: date

    def to_dict(self) -> Dict[str, date]:
        return {
            "start_date": self.start_date,
            "end_date": self.end_date,
        }


# Employee report models
class EmployeeAllocationReport(BaseModel):
    employee_id: int
    employee_name: str
    employee_no: str
    department_name: Optional[str] = None
    total_allocation: int
    project_count: int
    projects: List[Dict[str, Any]]
    is_valid: bool
    month: str


class EmployeeAllocationReportFilter(PaginationParams):
    month: str
    department_id: Optional[int] = None
    employee_id: Optional[int] = None
    include_invalid_only: bool = False


class EmployeeAllocationReportResponse(PaginatedResponse):
    items: List[EmployeeAllocationReport]


# Project report models
class ProjectSummaryReport(BaseModel):
    project_id: int
    project_name: str
    project_code: Optional[str] = None
    client_name: str
    status: str
    phase: Optional[str] = None
    owner_name: Optional[str] = None
    start_date: Optional[date] = None
    end_date: Optional[date] = None
    contract_amount: Optional[float] = None
    employee_count: int
    total_allocation: int


class ProjectSummaryReportFilter(PaginationParams):
    status: Optional[str] = None
    client_id: Optional[int] = None
    owner_id: Optional[int] = None


class ProjectSummaryReportResponse(PaginatedResponse):
    items: List[ProjectSummaryReport]


# Department report models
class DepartmentSummaryReport(BaseModel):
    department_id: int
    department_name: str
    depth: int = 0
    employee_count: int
    active_project_count: int
    total_allocation: int
    avg_allocation: float


class DepartmentSummaryReportResponse(PaginatedResponse):
    items: List[DepartmentSummaryReport]


# Recruitment report models
class RecruitmentFunnelReport(BaseModel):
    job_id: int
    job_title: str
    department_name: Optional[str] = None
    status: str
    headcount: int
    filled_count: int
    candidates_new: int
    candidates_screening: int
    candidates_interview: int
    candidates_offered: int
    candidates_hired: int
    candidates_rejected: int
    conversion_rate: float


class RecruitmentFunnelReportFilter(PaginationParams):
    department_id: Optional[int] = None
    status: Optional[str] = None


class RecruitmentFunnelReportResponse(PaginatedResponse):
    items: List[RecruitmentFunnelReport]


# Monthly trend report
class MonthlyTrendPoint(BaseModel):
    month: str
    value: float
    label: Optional[str] = None


class MonthlyTrendReport(BaseModel):
    metric: str
    data: List[MonthlyTrendPoint]
    total: float
    average: float
    trend: str  # up, down, stable


# Export request
class ExportRequest(BaseModel):
    report_type: str
    format: str = "xlsx"  # xlsx, csv, pdf
    filters: Dict[str, Any] = {}
    include_charts: bool = False


class ExportResponse(BaseResponse):
    file_path: str
    file_name: str
    file_size: int
    created_at: datetime


# Dashboard statistics
class DashboardStats(BaseModel):
    total_employees: int
    active_employees: int
    total_projects: int
    active_projects: int
    total_clients: int
    open_positions: int
    pending_approvals: int
    allocation_issues: int


class DashboardResponse(BaseResponse):
    stats: DashboardStats
    allocation_summary: List[Dict[str, Any]]
    project_status_distribution: List[Dict[str, Any]]
    recruitment_pipeline: List[Dict[str, Any]]
