// Ignore row clicks when the user selected text to copy or clicked an interactive element inside the row.
// Shared by the DataGrid and the antd Table wrapper so both behave the same.
export function shouldIgnoreRowClick(event: React.MouseEvent<HTMLElement>): boolean {
  const selection = typeof window !== 'undefined' ? window.getSelection?.()?.toString().trim() : ''
  if (selection) return true
  const target = event.target as HTMLElement | null
  if (!target) return false
  return Boolean(
    target.closest(
      'button, a, input, textarea, select, [role="button"], [role="menuitem"], [role="checkbox"], [data-field="actions"]',
    ),
  )
}
