import { useEffect, useRef, useState } from 'react'

interface Props {
  onCode: (code: string) => void
  onClose: () => void
}

interface Detector {
  detect(source: HTMLVideoElement): Promise<{ rawValue: string }[]>
}

declare global {
  interface Window {
    BarcodeDetector?: new (options: { formats: string[] }) => Detector
  }
}

/** cameraScanSupported reports whether this browser can read barcodes from the camera. */
export function cameraScanSupported(): boolean {
  return typeof window !== 'undefined' && 'BarcodeDetector' in window && Boolean(navigator.mediaDevices?.getUserMedia)
}

/** CameraScanner reads a barcode with the phone or tablet camera, for tills without a scanner. */
export default function CameraScanner({ onCode, onClose }: Props) {
  const video = useRef<HTMLVideoElement>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let stream: MediaStream | null = null
    let timer = 0
    const detector = new window.BarcodeDetector!({ formats: ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'itf'] })
    navigator.mediaDevices
      .getUserMedia({ video: { facingMode: 'environment' } })
      .then(async (s) => {
        stream = s
        video.current!.srcObject = s
        await video.current!.play()
        const look = async () => {
          const found = await detector.detect(video.current!).catch(() => [])
          if (found[0]?.rawValue) {
            onCode(found[0].rawValue)
            return
          }
          timer = window.setTimeout(look, 250)
        }
        void look()
      })
      .catch(() => setError('The camera could not be opened.'))
    return () => {
      window.clearTimeout(timer)
      stream?.getTracks().forEach((t) => t.stop())
    }
  }, [onCode])

  return (
    <div className="overlay" role="dialog" aria-modal aria-label="Scan with camera">
      <div className="card dialog">
        <h2>Point the camera at the barcode</h2>
        {error ? <p className="error">{error}</p> : <video ref={video} className="camera" muted playsInline />}
        <div className="actions">
          <button type="button" onClick={onClose}>Close</button>
        </div>
      </div>
    </div>
  )
}
