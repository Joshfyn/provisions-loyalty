import { useEffect, useRef } from 'react'

import { ScanBuffer } from '../lib/scan'

/** useScanner calls onScan with each code a keyboard-style barcode scanner types, wherever the focus is. */
export function useScanner(onScan: (code: string) => void) {
  const handler = useRef(onScan)
  handler.current = onScan

  useEffect(() => {
    const buffer = new ScanBuffer()
    function onKey(e: KeyboardEvent) {
      const code = buffer.push(e.key, e.timeStamp)
      if (code) {
        e.preventDefault()
        handler.current(code)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])
}
