import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ImageGallery } from './ImageGallery'

const attachments = [
  { id: 11, url: '/api/attachments/11', mime: 'image/png', width: 400, height: 300, size: 1024 },
]

describe('ImageGallery dialog', () => {
  afterEach(cleanup)

  it('locks the page, traps Tab on the close button, and restores focus on close', () => {
    render(<ImageGallery attachments={attachments} />)
    const trigger = screen.getByRole('button', { name: 'View image 1' })
    fireEvent.click(trigger)

    const close = screen.getByRole('button', { name: 'Close preview' })
    expect(document.body.style.overflow).toBe('hidden')
    expect(document.activeElement).toBe(close)

    fireEvent.keyDown(window, { key: 'Tab' })
    expect(document.activeElement).toBe(close)
    fireEvent.keyDown(window, { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(close)

    fireEvent.keyDown(window, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(document.body.style.overflow).toBe('')
    expect(document.activeElement).toBe(trigger)
  })
})
