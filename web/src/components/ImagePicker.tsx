import { useEffect, useRef, useState, type ClipboardEvent, type DragEvent } from 'react'
import { useDeleteAttachment, useUploadAttachment } from '../api/queries'
import type { Attachment } from '../api/types'
import { useT } from '../i18n'
import { Button } from './Button'
import { ImageIcon, XIcon } from './Icons'
import { toast } from './Toast'
import s from './ImagePicker.module.css'

export function extractClipboardImages(e: ClipboardEvent): File[] {
  const out: File[] = []
  for (const item of Array.from(e.clipboardData?.items ?? [])) {
    if (item.kind === 'file' && item.type.startsWith('image/')) { const f = item.getAsFile(); if (f) out.push(f) }
  }
  return out
}

export function useImageUpload(items: Attachment[], onChange: (next: Attachment[]) => void, max: number) {
  const t = useT()
  const [uploading, setUploading] = useState(0)
  const [failed, setFailed] = useState<{ file: File; message: string }[]>([])
  const upload = useUploadAttachment(), itemsRef = useRef(items), pendingRef = useRef(0)
  useEffect(() => { itemsRef.current = items }, [items])
  const replaceItems = (next: Attachment[]) => { itemsRef.current = next; onChange(next) }
  const removeItem = (att: Attachment) => replaceItems(itemsRef.current.filter((x) => x.id !== att.id))
  const removeFailure = (file: File) => setFailed((current) => current.filter((entry) => entry.file !== file))

  async function uploadFiles(files: File[]) {
    pendingRef.current += files.length; setUploading((n) => n + files.length)
    for (const file of files) {
      try { const saved = await upload.mutateAsync(file); replaceItems([...itemsRef.current, saved]) }
      catch (err) { setFailed((current) => [...current, { file, message: err instanceof Error ? err.message : t('error.unknown') }]) }
      finally { pendingRef.current -= 1; setUploading((n) => Math.max(0, n - 1)) }
    }
  }

  function addFiles(list: FileList | File[]) {
    const files = Array.from(list).filter((f) => f.type.startsWith('image/'))
    if (!files.length) return
    const room = Math.max(0, max - itemsRef.current.length - failed.length - pendingRef.current)
    if (room === 0) { toast.error(t('images.maxReached', { n: max })); return }
    if (files.length > room) toast.error(t('images.maxReached', { n: max }))
    void uploadFiles(files.slice(0, room))
  }

  return {
    addFiles, removeItem, uploading, failed, removeFailure, clearFailures: () => setFailed([]),
    retry: (file: File) => { removeFailure(file); void uploadFiles([file]) },
    remaining: Math.max(0, max - items.length - failed.length - uploading), full: items.length + failed.length >= max,
    onPaste: (e: ClipboardEvent) => { const f = extractClipboardImages(e); if (f.length) { e.preventDefault(); void addFiles(f) } },
  }
}

export type ImageUpload = ReturnType<typeof useImageUpload>

export function ImagePicker({ upload, items, max, compact = false, deferDelete = false }: {
  upload: ImageUpload; items: Attachment[]; max: number; compact?: boolean; deferDelete?: boolean
}) {
  const t = useT()
  const inputRef = useRef<HTMLInputElement>(null), [dragging, setDragging] = useState(false), del = useDeleteAttachment()
  const { addFiles, removeItem, uploading, remaining, full, failed, removeFailure, retry } = upload
  return (
    <div className={s.wrap}>
      {items.length > 0 && (
        <div className={s.grid}>
          {items.map((att, i) => (
            <div key={att.id} className={s.thumb}>
              <img src={att.url} alt="" loading="lazy" />
              <button type="button" className={s.remove} aria-label={t('images.removeN', { n: i + 1 })} title={t('images.remove')}
                onClick={() => { removeItem(att); if (!deferDelete) del.mutate(att.id, { onError: () => {} }) }}><XIcon size={14} /></button>
            </div>
          ))}
        </div>
      )}
      {failed.map(({ file, message }, i) => (
        <div className="stack" key={`${file.name}-${i}`}>
          <p className="error-text small" role="alert">{file.name}: {message}</p>
          <div className="row">
            <Button variant="secondary" size="sm" disabled={uploading > 0} onClick={() => retry(file)}>{t('images.retry')}</Button>
            <Button variant="ghost" size="sm" onClick={() => removeFailure(file)}>{t('images.remove')}</Button>
          </div>
        </div>
      ))}
      {!full && (
        <button type="button" className={`${s.dropzone} ${dragging ? s.dropzoneActive : ''} ${uploading > 0 ? s.dropzoneDisabled : ''}`}
          onClick={() => inputRef.current?.click()} onDragOver={(e) => { e.preventDefault(); setDragging(true) }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e: DragEvent) => { e.preventDefault(); setDragging(false); if (!full && e.dataTransfer.files.length) void addFiles(e.dataTransfer.files) }}
          disabled={uploading > 0}>
          <span className={s.dropText}><ImageIcon size={15} /><span>{uploading > 0 ? t('images.uploading') : compact ? t('images.addShort') : t('images.addHint')}</span></span>
          <span className={s.limit}>{items.length}/{max}</span>
        </button>
      )}
      <input ref={inputRef} type="file" accept="image/png,image/jpeg,image/gif" multiple={remaining > 1} className={s.hiddenInput}
        onChange={(e) => { if (e.target.files) void addFiles(e.target.files); e.target.value = '' }} />
    </div>
  )
}
