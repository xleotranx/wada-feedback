import { useCallback, useEffect, useRef, useState } from 'react'
import type { Attachment } from '../api/types'
import { useT } from '../i18n'
import { XIcon } from './Icons'
import s from './ImageGallery.module.css'

export function ImageGallery({ attachments }: { attachments?: Attachment[] }) {
  const t = useT()
  const [open, setOpen] = useState<Attachment | null>(null)
  const triggerRef = useRef<HTMLButtonElement | null>(null)

  const close = useCallback(() => {
    setOpen(null)
    triggerRef.current?.focus()
  }, [])

  useEffect(() => {
    if (!open) return
    function onKeyDown(e: KeyboardEvent) {
      if (e.key !== 'Escape') return
      // The preview sits above other dialogs; close only the preview.
      e.preventDefault()
      e.stopPropagation()
      close()
    }
    window.addEventListener('keydown', onKeyDown, true)
    return () => window.removeEventListener('keydown', onKeyDown, true)
  }, [open, close])

  if (!attachments || attachments.length === 0) return null

  return (
    <>
      <div className={s.grid}>
        {attachments.map((att, idx) => (
          <button
            key={att.id}
            type="button"
            className={s.thumbBtn}
            onClick={(e) => {
              triggerRef.current = e.currentTarget
              setOpen(att)
            }}
            aria-label={t('images.openAria', { n: idx + 1 })}
          >
            <img src={att.url} alt="" className={s.thumbImg} loading="lazy" />
          </button>
        ))}
      </div>

      {open && (
        <div
          className={s.backdrop}
          role="dialog"
          aria-modal="true"
          aria-label={t('images.previewAria')}
          onClick={close}
        >
          <div className={s.dialog} onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className={s.closeBtn}
              onClick={close}
              aria-label={t('images.close')}
              autoFocus
            >
              <XIcon size={16} />
            </button>
            <img src={open.url} alt="" className={s.fullImg} />
          </div>
        </div>
      )}
    </>
  )
}
