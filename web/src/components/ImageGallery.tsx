import { useEffect, useState } from 'react'
import type { Attachment } from '../api/types'
import { useT } from '../i18n'
import { XIcon } from './Icons'
import s from './ImageGallery.module.css'

export function ImageGallery({ attachments }: { attachments?: Attachment[] }) {
  const t = useT()
  const [open, setOpen] = useState<Attachment | null>(null)

  useEffect(() => {
    if (!open) return
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') setOpen(null)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open])

  if (!attachments || attachments.length === 0) return null

  return (
    <>
      <div className={s.grid}>
        {attachments.map((att, idx) => (
          <button
            key={att.id}
            type="button"
            className={s.thumbBtn}
            onClick={() => setOpen(att)}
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
          onClick={() => setOpen(null)}
        >
          <div className={s.dialog} onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className={s.closeBtn}
              onClick={() => setOpen(null)}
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
