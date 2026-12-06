import { useEffect, useState } from 'react'
import { fetchEmbedImage } from '../api/client'

/** The embed iframe authenticates with a bearer token, which <img> cannot send,
 *  so images are fetched once and shown from a blob URL. Outside the embed (or
 *  with no token) the plain URL is used and the cookie works as usual. */
export function useEmbedImage(url: string): string {
  const [src, setSrc] = useState(url)

  useEffect(() => {
    setSrc(url)
    let objectUrl: string | null = null
    let cancelled = false
    void fetchEmbedImage(url)
      .then((fetched) => {
        if (!fetched) return
        if (cancelled) {
          URL.revokeObjectURL(fetched)
          return
        }
        objectUrl = fetched
        setSrc(fetched)
      })
      .catch(() => {})
    return () => {
      cancelled = true
      if (objectUrl) URL.revokeObjectURL(objectUrl)
    }
  }, [url])

  return src
}
