import os
import pandas as pd
from datetime import datetime
from typing import List, Any, Dict
from app.config import get_settings
from app.models.schemas import (
    EmployeeAllocationReport,
    ProjectSummaryReport,
    DepartmentSummaryReport,
    RecruitmentFunnelReport,
    MonthlyTrendReport,
    ExportRequest,
    ExportResponse,
)

settings = get_settings()


class ExportService:
    """Service for exporting reports to various formats."""

    def __init__(self):
        self.export_dir = settings.export_dir
        os.makedirs(self.export_dir, exist_ok=True)

    def export_to_xlsx(
        self,
        data: List[Any],
        report_type: str,
        filename: str = None,
        include_charts: bool = False,
    ) -> ExportResponse:
        """Export data to Excel format."""

        if not filename:
            filename = f"{report_type}_{datetime.now().strftime('%Y%m%d_%H%M%S')}.xlsx"

        filepath = os.path.join(self.export_dir, filename)

        # Convert data to DataFrame
        df = self._convert_to_dataframe(data, report_type)

        # Write to Excel
        with pd.ExcelWriter(filepath, engine="xlsxwriter") as writer:
            df.to_excel(writer, sheet_name="Report", index=False)

            # Get workbook and worksheet for formatting
            workbook = writer.book
            worksheet = writer.sheets["Report"]

            # Add header formatting
            header_format = workbook.add_format({
                "bold": True,
                "bg_color": "#4F81BD",
                "font_color": "white",
                "border": 1,
            })

            for col_num, col_name in enumerate(df.columns):
                worksheet.write(0, col_num, col_name, header_format)

            # Auto-adjust column widths
            for i, col in enumerate(df.columns):
                max_len = max(df[col].astype(str).str.len().max(), len(col)) + 2
                worksheet.set_column(i, i, max_len)

            # Add charts if requested
            if include_charts:
                self._add_charts(writer, df, report_type)

        # Get file size
        file_size = os.path.getsize(filepath)

        return ExportResponse(
            success=True,
            file_path=f"/reports/download?path={filepath}",
            file_name=filename,
            file_size=file_size,
            created_at=datetime.now(),
        )

    def export_to_csv(
        self,
        data: List[Any],
        report_type: str,
        filename: str = None,
    ) -> ExportResponse:
        """Export data to CSV format."""

        if not filename:
            filename = f"{report_type}_{datetime.now().strftime('%Y%m%d_%H%M%S')}.csv"

        filepath = os.path.join(self.export_dir, filename)

        # Convert data to DataFrame
        df = self._convert_to_dataframe(data, report_type)

        # Write to CSV
        df.to_csv(filepath, index=False, encoding="utf-8-sig")

        file_size = os.path.getsize(filepath)

        return ExportResponse(
            success=True,
            file_path=f"/reports/download?path={filepath}",
            file_name=filename,
            file_size=file_size,
            created_at=datetime.now(),
        )

    def _convert_to_dataframe(self, data: List[Any], report_type: str) -> pd.DataFrame:
        """Convert report data to DataFrame."""

        if not data:
            return pd.DataFrame()

        if report_type == "employee_allocation":
            records = [
                {
                    "员工ID": d.employee_id,
                    "员工姓名": d.employee_name,
                    "员工编号": d.employee_no,
                    "部门": d.department_name or "",
                    "总分配率": d.total_allocation,
                    "项目数": d.project_count,
                    "是否有效": "是" if d.is_valid else "否",
                    "月份": d.month,
                }
                for d in data
            ]
        elif report_type == "project_summary":
            records = [
                {
                    "项目ID": d.project_id,
                    "项目名称": d.project_name,
                    "项目代码": d.project_code or "",
                    "客户": d.client_name,
                    "状态": d.status,
                    "阶段": d.phase or "",
                    "负责人": d.owner_name or "",
                    "开始日期": d.start_date or "",
                    "结束日期": d.end_date or "",
                    "合同金额": d.contract_amount or "",
                    "员工数": d.employee_count,
                    "总分配率": d.total_allocation,
                }
                for d in data
            ]
        elif report_type == "department_summary":
            records = [
                {
                    "部门ID": d.department_id,
                    "部门名称": d.department_name,
                    "员工数": d.employee_count,
                    "活跃项目数": d.active_project_count,
                    "总分配率": d.total_allocation,
                    "平均分配率": round(d.avg_allocation, 2),
                }
                for d in data
            ]
        elif report_type == "recruitment_funnel":
            records = [
                {
                    "职位ID": d.job_id,
                    "职位名称": d.job_title,
                    "部门": d.department_name or "",
                    "状态": d.status,
                    "招聘人数": d.headcount,
                    "已入职": d.filled_count,
                    "新候选人": d.candidates_new,
                    "筛选中": d.candidates_screening,
                    "面试中": d.candidates_interview,
                    "已发Offer": d.candidates_offered,
                    "已入职": d.candidates_hired,
                    "已拒绝": d.candidates_rejected,
                    "转化率": d.conversion_rate,
                }
                for d in data
            ]
        elif report_type == "monthly_trend":
            if isinstance(data, MonthlyTrendReport):
                records = [
                    {
                        "月份": p.month,
                        "数值": p.value,
                        "标签": p.label or "",
                    }
                    for p in data.data
                ]
            else:
                records = []
        else:
            # Generic conversion
            records = [d.__dict__ if hasattr(d, "__dict__") else d for d in data]

        return pd.DataFrame(records)

    def _add_charts(self, writer, df: pd.DataFrame, report_type: str):
        """Add charts to Excel report."""

        workbook = writer.book
        worksheet = writer.sheets["Report"]

        if report_type == "employee_allocation":
            # Add allocation bar chart
            chart = workbook.add_chart({"type": "bar"})
            chart.add_series({
                "name": "总分配率",
                "categories": ["Report", 1, 0, len(df), 0],  # Employee names
                "values": ["Report", 1, 4, len(df), 4],  # Allocation
                "fill": {"color": "#4F81BD"},
            })
            chart.set_title({"name": "员工分配率分布"})
            chart.set_x_axis({"name": "员工"})
            chart.set_y_axis({"name": "分配率 (%)"})
            worksheet.insert_chart("J2", chart)

        elif report_type == "project_summary":
            # Add employee count pie chart
            chart = workbook.add_chart({"type": "pie"})
            chart.add_series({
                "name": "员工数",
                "categories": ["Report", 1, 0, min(len(df), 10), 0],
                "values": ["Report", 1, 10, min(len(df), 10), 10],
            })
            chart.set_title({"name": "项目员工分布"})
            worksheet.insert_chart("L2", chart)

        elif report_type == "department_summary":
            # Add employee count bar chart
            chart = workbook.add_chart({"type": "bar"})
            chart.add_series({
                "name": "员工数",
                "categories": ["Report", 1, 1, len(df), 1],
                "values": ["Report", 1, 2, len(df), 2],
                "fill": {"color": "#9BBB59"},
            })
            chart.set_title({"name": "部门员工分布"})
            worksheet.insert_chart("G2", chart)

        elif report_type == "recruitment_funnel":
            # Add conversion rate bar chart
            chart = workbook.add_chart({"type": "bar"})
            chart.add_series({
                "name": "转化率",
                "categories": ["Report", 1, 0, len(df), 0],
                "values": ["Report", 1, 13, len(df), 13],
                "fill": {"color": "#C0504D"},
            })
            chart.set_title({"name": "招聘转化率"})
            worksheet.insert_chart("N2", chart)