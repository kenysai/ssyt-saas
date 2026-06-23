from datetime import date, datetime, timedelta
from typing import Tuple, List
import calendar


def parse_month(month_str: str) -> Tuple[int, int]:
    """Parse month string to year and month number."""
    year, month = map(int, month_str.split("-"))
    return year, month


def get_month_range(year: int, month: int) -> Tuple[date, date]:
    """Get first and last day of a month."""
    first_day = date(year, month, 1)
    last_day = date(year, month, calendar.monthrange(year, month)[1])
    return first_day, last_day


def get_months_between(start_month: str, end_month: str) -> List[str]:
    """Get list of months between two dates (inclusive)."""
    start_year, start_mon = parse_month(start_month)
    end_year, end_mon = parse_month(end_month)

    months = []
    current_year, current_mon = start_year, start_mon

    while (current_year, current_mon) <= (end_year, end_mon):
        months.append(f"{current_year}-{current_mon:02d}")
        current_mon += 1
        if current_mon > 12:
            current_mon = 1
            current_year += 1

    return months


def get_previous_month(month_str: str) -> str:
    """Get previous month string."""
    year, month = parse_month(month_str)
    if month == 1:
        return f"{year - 1}-12"
    return f"{year}-{month - 1:02d}"


def get_next_month(month_str: str) -> str:
    """Get next month string."""
    year, month = parse_month(month_str)
    if month == 12:
        return f"{year + 1}-01"
    return f"{year}-{month + 1:02d}"


def date_to_month(d: date) -> str:
    """Convert date to month string."""
    return f"{d.year}-{d.month:02d}"


def is_valid_month(month_str: str) -> bool:
    """Check if month string is valid."""
    try:
        year, month = parse_month(month_str)
        return 1 <= month <= 12 and year >= 2000
    except:
        return False


def get_quarter(month: int) -> int:
    """Get quarter number from month."""
    return (month - 1) // 3 + 1


def get_quarter_months(year: int, quarter: int) -> List[str]:
    """Get months in a quarter."""
    start_month = (quarter - 1) * 3 + 1
    return [f"{year}-{m:02d}" for m in range(start_month, start_month + 3)]