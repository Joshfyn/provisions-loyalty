import type { PaperWidth } from '../lib/db'
import { receiptLines, type ReceiptInput } from '../lib/receipt'

interface Props {
  receipt: ReceiptInput
  paper: PaperWidth
}

/** Receipt is the print-only copy of the last sale, laid out for the thermal roll. */
export default function Receipt({ receipt, paper }: Props) {
  return (
    <div className={`print-receipt paper-${paper}`} aria-hidden>
      <style>{`@media print { @page { size: ${paper}mm auto; margin: 0 } }`}</style>
      <pre>{receiptLines(receipt, paper).join('\n')}</pre>
    </div>
  )
}
