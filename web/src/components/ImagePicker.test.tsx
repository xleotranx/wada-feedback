import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Attachment } from '../api/types'
import { useImageUpload } from './ImagePicker'

function attachment(id: number): Attachment {
  return { id, url: `/api/attachments/${id}`, mime: 'image/png', width: 10, height: 10, size: 10 }
}

function Harness({ initial = [] }: { initial?: Attachment[] }) {
  const [items, setItems] = useState<Attachment[]>(initial)
  const upload = useImageUpload(items, setItems, 2)
  const add = () => void upload.addFiles([new File(['x'], `new-${Date.now()}.png`, { type: 'image/png' })])
  return (
    <div>
      <button type="button" onClick={add}>
        Add image
      </button>
      <button type="button" onClick={() => upload.removeItem(items[0]!)}>
        Remove first
      </button>
      <output data-testid="items">{items.map((item) => item.id).join(',')}</output>
    </div>
  )
}

describe('useImageUpload', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('keeps an upload that finishes after the admin removes another image', async () => {
    const uploads: Array<(response: Response) => void> = []
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>((resolve) => uploads.push(resolve))),
    )
    const existing = attachment(1)
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Harness initial={[existing]} />
      </QueryClientProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Add image' }))
    await waitFor(() => expect(uploads).toHaveLength(1))
    fireEvent.click(screen.getByRole('button', { name: 'Remove first' }))
    expect(screen.getByTestId('items').textContent).toBe('')

    uploads[0]!(new Response(JSON.stringify(attachment(2)), { status: 201 }))
    await waitFor(() => expect(screen.getByTestId('items').textContent).toBe('2'))
  })

  it('counts in-flight uploads against the maximum', async () => {
    const uploads: Array<(response: Response) => void> = []
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>((resolve) => uploads.push(resolve))),
    )
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Harness />
      </QueryClientProvider>,
    )

    const add = screen.getByRole('button', { name: 'Add image' })
    fireEvent.click(add)
    fireEvent.click(add)
    await waitFor(() => expect(uploads).toHaveLength(2))
    fireEvent.click(add)
    expect(uploads).toHaveLength(2)

    uploads[1]!(new Response(JSON.stringify(attachment(2)), { status: 201 }))
    uploads[0]!(new Response(JSON.stringify(attachment(1)), { status: 201 }))
    await waitFor(() => expect(screen.getByTestId('items').textContent).toBe('2,1'))
  })
})
