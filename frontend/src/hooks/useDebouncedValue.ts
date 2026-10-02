import { useEffect, useState } from 'react'

// Returns `value` after it has stopped changing for `delay` ms. Used for
// search inputs so the list query key (and the request) only changes once
// the user pauses typing.
export function useDebouncedValue<T>(value: T, delay = 300): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay)
    return () => clearTimeout(timer)
  }, [value, delay])
  return debounced
}
