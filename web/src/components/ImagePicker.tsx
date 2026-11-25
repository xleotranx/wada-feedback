import { useRef, useState, type ClipboardEvent, type DragEvent } from 'react'
import { useDeleteAttachment, useUploadAttachment } from '../api/queries'
import type { Attachment } from '../api/types'
import { useT } from '../i18n'
import { ImageIcon, XIcon } from './Icons'
import { toast } from './Toast'
import s from './ImagePicker.module.css'

export function extractClipboardImages(e: ClipboardEvent): File[] {
  const files: File[] = []
  const items = e.clipboardData?.items
  if (!items) return files
  for (const item of Array.from(items)) {
    if (item.kind === 'file' && item.type.startsWith('image/')) {
      const f = item.getAsFile()
      if (f) files.push(f)
    }
  }
  return files
}

export function useImageUpload(
  items: Attachment[],
  onChange: (next: Attachment[]) => void,
  max: number,
) {
  const t = useT()
  const [uploading, setUploading] = useState(0)
  const upload = useUploadAttachment()
  const remaining = Math.max(0, max - items.length)

  async function addFiles(list: FileList | File[]) {
    const files = Array.from(list).filter((f) => f.type.startsWith('image/'))
    if (files.length === 0) return
    const slice = files.slice(0, remaining)
    if (slice.length === 0) {
      toast.error(t('images.maxReached', { n: max }))
      return
    }
    let current = items
    setUploading((n) => n + slice.length)
    try {
      for (const file of slice) {
        try {
          const att = await upload.mutateAsync(file)
          current = [...current, att]
          onChange(current)
        } catch (err) {
          toast.error(err instanceof Error ? err.message : t('error.unknown'))
        }
      }
    } finally {
      setUploading((n) => Math.max(0, n - slice.length))
    }
  }

  function onPaste(e: ClipboardEvent) {
    const files = extractClipboardImages(e)
    if (files.length > 0) {
      e.preventDefault()
      void addFiles(files)
    }
  }

  return { addFiles, onPaste, uploading, remaining, full: remaining === 0 }
}

export function ImagePicker({
  items,
  onChange,
  max,
  compact = false,
  deferDelete = false,
}: {
  items: Attachment[]
  onChange: (next: Attachment[]) => void
  max: number
  compact?: boolean
  deferDelete?: boolean
}) {
  const t = useT()
  const inputRef = useRef<HTMLInputElement>(null)
  const [dragging, setDragging] = useState(false)
  const del = useDeleteAttachment()
  const { addFiles, uploading, remaining, full } = useImageUpload(items, onChange, max)

  function onDrop(e: DragEvent) {
    e.preventDefault()
    setDragging(false)
    if (!full && e.dataTransfer.files.length > 0) {
      void addFiles(e.dataTransfer.files)
    }
  }

  function remove(att: Attachment) {
    onChange(items.filter((x) => x.id !== att.id))
    if (!deferDelete) {
      del.mutate(att.id, { onError: () => {} })
    }
  }

  return (
    <div className={s.wrap}>
      {items.length > 0 && (
        <div className={s.grid}>
          {items.map((att) => (
            <div key={att.id} className={s.thumb}>
              <img src={att.url} alt="" loading="lazy" />
              <button
                type="button"
                className={s.remove}
                onClick={() => remove(att)}
                aria-label={t('images.remove')}
                title={t('images.remove')}
              >
                <XIcon size={12} />
              </button>
            </div>
          ))}
        </div>
      )}

      {!full && (
        <button
          type="button"
          className={`${s.dropzone} ${dragging ? s.dropzoneActive : ''} ${uploading > 0 ? s.dropzoneDisabled : ''}`}
          onClick={() => inputRef.current?.click()}
          onDragOver={(e) => {
            e.preventDefault()
            setDragging(true)
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={onDrop}
          disabled={uploading > 0}
        >
          <span className={s.dropText}>
            <ImageIcon size={15} />
            <span>
              {uploading > 0
                ? t('images.uploading')
                : compact
                  ? t('images.addShort')
                  : t('images.addHint')}
            </span>
          </span>
          <span className={s.limit}>
            {items.length}/{max}
          </span>
        </button>
      )}

      <input
        ref={inputRef}
        type="file"
        accept="image/png,image/jpeg,image/gif"
        multiple={remaining > 1}
        className={s.hiddenInput}
        onChange={(e) => {
          if (e.target.files) void addFiles(e.target.files)
          e.target.value = ''
        }}
      />
    </div>
  )
}
