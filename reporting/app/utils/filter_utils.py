from typing import Dict, Any, List, Optional
from datetime import date, datetime


def apply_filters(
    query: str,
    conditions: List[str],
    params: Dict[str, Any],
) -> tuple[str, Dict[str, Any]]:
    """Apply filter conditions to a SQL query."""
    if conditions:
        query += " WHERE " + " AND ".join(conditions)
    return query, params


def add_condition(
    conditions: List[str],
    params: Dict[str, Any],
    field: str,
    value: Any,
    operator: str = "=",
    param_name: str = None,
) -> None:
    """Add a condition to the filter list."""
    if value is None:
        return

    param_name = param_name or field.replace(".", "_")
    conditions.append(f"{field} {operator} :{param_name}")
    params[param_name] = value


def add_like_condition(
    conditions: List[str],
    params: Dict[str, Any],
    field: str,
    value: str,
    param_name: str = None,
) -> None:
    """Add a LIKE condition with wildcards."""
    if not value:
        return

    param_name = param_name or field.replace(".", "_")
    conditions.append(f"{field} ILIKE :{param_name}")
    params[param_name] = f"%{value}%"


def add_in_condition(
    conditions: List[str],
    params: Dict[str, Any],
    field: str,
    values: List[Any],
    param_name: str = None,
) -> None:
    """Add an IN condition."""
    if not values:
        return

    param_name = param_name or field.replace(".", "_")
    placeholders = [f":{param_name}_{i}" for i in range(len(values))]
    conditions.append(f"{field} IN ({', '.join(placeholders)})")

    for i, v in enumerate(values):
        params[f"{param_name}_{i}"] = v


def add_date_range_condition(
    conditions: List[str],
    params: Dict[str, Any],
    field: str,
    start_date: Optional[date],
    end_date: Optional[date],
    param_prefix: str = None,
) -> None:
    """Add date range conditions."""
    param_prefix = param_prefix or field.replace(".", "_")

    if start_date:
        conditions.append(f"{field} >= :{param_prefix}_start")
        params[f"{param_prefix}_start"] = start_date

    if end_date:
        conditions.append(f"{field} <= :{param_prefix}_end")
        params[f"{param_prefix}_end"] = end_date


def validate_sort_field(
    field: str,
    allowed_fields: List[str],
    default: str = "id",
) -> str:
    """Validate and return a safe sort field."""
    if field in allowed_fields:
        return field
    return default


def get_pagination_params(
    page: int,
    page_size: int,
    max_page_size: int = 100,
) -> tuple[int, int]:
    """Get validated pagination parameters."""
    page = max(1, page)
    page_size = min(max(1, page_size), max_page_size)
    offset = (page - 1) * page_size
    return page_size, offset


class FilterBuilder:
    """Builder for constructing filter conditions."""

    def __init__(self):
        self.conditions: List[str] = []
        self.params: Dict[str, Any] = {}

    def eq(self, field: str, value: Any, param_name: str = None) -> "FilterBuilder":
        """Add equality condition."""
        add_condition(self.conditions, self.params, field, value, "=", param_name)
        return self

    def ne(self, field: str, value: Any, param_name: str = None) -> "FilterBuilder":
        """Add not equal condition."""
        add_condition(self.conditions, self.params, field, value, "!=", param_name)
        return self

    def like(self, field: str, value: str, param_name: str = None) -> "FilterBuilder":
        """Add LIKE condition."""
        add_like_condition(self.conditions, self.params, field, value, param_name)
        return self

    def in_list(self, field: str, values: List[Any], param_name: str = None) -> "FilterBuilder":
        """Add IN condition."""
        add_in_condition(self.conditions, self.params, field, values, param_name)
        return self

    def date_range(
        self,
        field: str,
        start_date: Optional[date],
        end_date: Optional[date],
        param_prefix: str = None,
    ) -> "FilterBuilder":
        """Add date range condition."""
        add_date_range_condition(
            self.conditions, self.params, field, start_date, end_date, param_prefix
        )
        return self

    def build(self) -> tuple[List[str], Dict[str, Any]]:
        """Build and return conditions and params."""
        return self.conditions, self.params

    def apply_to_query(self, query: str) -> tuple[str, Dict[str, Any]]:
        """Apply conditions to a query string."""
        return apply_filters(query, self.conditions, self.params)