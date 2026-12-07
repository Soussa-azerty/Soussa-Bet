export type CsvRow = Array<string | number>

// Text that starts like a formula gets a leading apostrophe, so a spreadsheet shows it instead of running it; numbers stay numbers.
const cellText = (cell: string | number) => (typeof cell === 'string' && /^[=+\-@\t\r]/.test(cell) ? `'${cell}` : String(cell))

/** RFC 4180 text: every cell quoted, quotes doubled, CRLF line ends. */
export const toCsv = (rows: CsvRow[]) => rows.map((row) => row.map((cell) => `"${cellText(cell).replace(/"/g, '""')}"`).join(',')).join('\r\n')

/** Saves the rows as a .csv download. The BOM makes Excel read Arabic and accents as UTF-8. */
export function downloadCsv(name: string, rows: CsvRow[]) {
  const url = URL.createObjectURL(new Blob([`﻿${toCsv(rows)}`], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = `${name}.csv`
  link.click()
  URL.revokeObjectURL(url)
}
