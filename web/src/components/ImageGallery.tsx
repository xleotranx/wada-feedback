import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import type { Attachment } from '../api/types'
import { useT } from '../i18n'
import { useEmbedImage } from './embedImage'
import { XIcon } from './Icons'
import { lockPageScroll } from './scrollLock'
import s from './ImageGallery.module.css'

function GalleryThumb({ att, label, onOpen }: { att: Attachment; label: string; onOpen: (e: MouseEvent<HTMLButtonElement>, att: Attachment) => void }) {
  const src = useEmbedImage(att.url)
  return (
    <button type="button" className={s.thumbBtn} onClick={(e) => onOpen(e, att)} aria-label={label}>
      <img src={src} alt="" className={s.thumbImg} loading="lazy" />
    </button>
  )
}

export function ImageGallery({ attachments }: { attachments?: Attachment[] }) {
  const t = useT()
  const [open, setOpen] = useState<Attachment | null>(null)
  const triggerRef = useRef<HTMLButtonElement | null>(null)
  const dialogRef = useRef<HTMLDivElement | null>(null)
  // A refetched post can drop or replace the image that is currently previewed.
  const shown = open ? (attachments?.find((a) => a.id === open.id) ?? null) : null
  const shownId = shown?.id
  const fullSrc = useEmbedImage(shown?.url ?? '')

  const close = useCallback(() => {
    setOpen(null)
    triggerRef.current?.focus()
  }, [])

  useEffect(() => {
    if (open && shownId === undefined) setOpen(null)
  }, [open, shownId])

  useEffect(() => {
    if (shownId === undefined) return
    const unlock = lockPageScroll()

    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        // The preview sits above other dialogs; close only the preview.
        e.preventDefault()
        e.stopPropagation()
        close()
        return
      }
      if (e.key !== 'Tab' || !dialogRef.current) return
      const selector =
        'button:not([disabled]), a[href], input, select, textarea, [tabindex]:not([tabindex="-1"])'
      const focusable = [...dialogRef.current.querySelectorAll<HTMLElement>(selector)].filter(
        (el) => el.offsetParent !== null,
      )
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (!first || !last) return
      if (!dialogRef.current.contains(document.activeElement)) {
        e.preventDefault()
        first.focus()
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault()
        last.focus()
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault()
        first.focus()
      }
    }

    window.addEventListener('keydown', onKeyDown, true)
    return () => {
      unlock()
      window.removeEventListener('keydown', onKeyDown, true)
    }
  }, [shownId, close])

  if (!attachments || attachments.length === 0) return null

  return (
    <>
      <div className={s.grid}>
        {attachments.map((att, idx) => (
          <GalleryThumb
            key={att.id}
            att={att}
            label={t('images.openAria', { n: idx + 1 })}
            onOpen={(e, opened) => {
              triggerRef.current = e.currentTarget
              setOpen(opened)
            }}
          />
        ))}
      </div>

      {shown && (
        <div
          className={s.backdrop}
          role="dialog"
          aria-modal="true"
          aria-label={t('images.previewAria')}
          onClick={close}
        >
          <div ref={dialogRef} className={s.dialog} onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className={s.closeBtn}
              onClick={close}
              aria-label={t('images.close')}
              autoFocus
            >
              <XIcon size={16} />
            </button>
            <img src={fullSrc} alt="" className={s.fullImg} />
          </div>
        </div>
      )}
    </>
  )
}
