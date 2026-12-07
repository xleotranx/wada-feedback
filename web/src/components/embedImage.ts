import { useEffect, useState } from 'react'
import { fetchEmbedImage } from '../api/client'

export function useEmbedImage(url: string): string {
  const [src, setSrc] = useState(url)
  useEffect(() => {
    setSrc(url)
    let objectUrl: string | null = null, cancelled = false
    void fetchEmbedImage(url).then((fetched) => {
      if (!fetched) return
      if (cancelled) { URL.revokeObjectURL(fetched); return }
      objectUrl = fetched; setSrc(fetched)
    }).catch(() => {})
    return () => { cancelled = true; if (objectUrl) URL.revokeObjectURL(objectUrl) }
  }, [url])
  return src
}
