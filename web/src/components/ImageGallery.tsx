import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import type { Attachment } from '../api/types'
import { useT } from '../i18n'
import { useEmbedImage } from './embedImage'
import { ArrowLeftIcon, ArrowRightIcon, XIcon } from './Icons'
import { lockPageScroll } from './scrollLock'
import s from './ImageGallery.module.css'

function GalleryThumb({ att, label, onOpen }: { att: Attachment; label: string; onOpen: (e: MouseEvent<HTMLButtonElement>, att: Attachment) => void }) {
  const src = useEmbedImage(att.url)
  return <button type="button" className={s.thumbBtn} onClick={(e) => onOpen(e, att)} aria-label={label}><img src={src} alt="" className={s.thumbImg} loading="lazy" /></button>
}

export function ImageGallery({ attachments }: { attachments?: Attachment[] }) {
  const t = useT()
  const [open, setOpen] = useState<Attachment | null>(null)
  const triggerRef = useRef<HTMLButtonElement | null>(null), dialogRef = useRef<HTMLDivElement | null>(null)
  const shown = open ? (attachments?.find((a) => a.id === open.id) ?? null) : null
  const shownId = shown?.id
  const shownIndex = shown && attachments ? attachments.findIndex((a) => a.id === shown.id) : -1
  const fullSrc = useEmbedImage(shown?.url ?? '')
  const close = useCallback(() => { setOpen(null); triggerRef.current?.focus() }, [])
  const move = useCallback((dir: number) => {
    setOpen((current) => {
      if (!current || !attachments || attachments.length < 2) return current
      const at = attachments.findIndex((a) => a.id === current.id)
      return at < 0 ? current : attachments[(at + dir + attachments.length) % attachments.length] ?? current
    })
  }, [attachments])

  useEffect(() => { if (open && shownId === undefined) setOpen(null) }, [open, shownId])
  useEffect(() => {
    if (shownId === undefined) return
    const unlock = lockPageScroll()
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(); return }
      if (e.key === 'ArrowLeft') { e.preventDefault(); move(-1); return }
      if (e.key === 'ArrowRight') { e.preventDefault(); move(1); return }
      if (e.key !== 'Tab' || !dialogRef.current) return
      const focusable = [...dialogRef.current.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], input, select, textarea, [tabindex]:not([tabindex="-1"])')].filter((el) => el.offsetParent !== null)
      const first = focusable[0], last = focusable[focusable.length - 1]
      if (!first || !last) return
      if (!dialogRef.current.contains(document.activeElement) || (!e.shiftKey && document.activeElement === last)) { e.preventDefault(); first.focus() }
      else if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus() }
    }
    window.addEventListener('keydown', onKeyDown, true)
    return () => { unlock(); window.removeEventListener('keydown', onKeyDown, true) }
  }, [shownId, close, move])

  if (!attachments || attachments.length === 0) return null
  return (
    <>
      <div className={s.grid}>
        {attachments.map((att, i) => (
          <GalleryThumb key={att.id} att={att} label={t('images.openAria', { n: i + 1 })}
            onOpen={(e, opened) => { triggerRef.current = e.currentTarget; setOpen(opened) }} />
        ))}
      </div>
      {shown && (
        <div className={s.backdrop} role="dialog" aria-modal="true" aria-label={t('images.previewAria')} onClick={close}>
          <div ref={dialogRef} className={s.dialog} onClick={(e) => e.stopPropagation()}>
            <button type="button" className={s.closeBtn} onClick={close} aria-label={t('images.close')} autoFocus><XIcon size={16} /></button>
            {attachments.length > 1 && (
              <>
                <button type="button" className={`${s.navBtn} ${s.navPrev}`} onClick={() => move(-1)} aria-label={t('images.prev')}><ArrowLeftIcon size={18} /></button>
                <button type="button" className={`${s.navBtn} ${s.navNext}`} onClick={() => move(1)} aria-label={t('images.next')}><ArrowRightIcon size={18} /></button>
                <span className={s.counter}>{shownIndex + 1} / {attachments.length}</span>
              </>
            )}
            <img src={fullSrc} alt="" className={s.fullImg} />
          </div>
        </div>
      )}
    </>
  )
}
