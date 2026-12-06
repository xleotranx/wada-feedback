import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useUnsavedChanges } from './useUnsavedChanges'

function DirtyForm() {
  const [dirty, setDirty] = useState(false)
  useUnsavedChanges(dirty, 'Leave?')
  return <button onClick={() => setDirty(true)}>Edit</button>
}

describe('useUnsavedChanges', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('asks before an internal link leaves a dirty form', () => {
    const confirm = vi.fn(() => false)
    vi.stubGlobal('confirm', confirm)
    render(<DirtyForm />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    const link = document.createElement('a')
    link.href = '/somewhere'
    document.body.appendChild(link)
    const event = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.dispatchEvent(event)

    expect(confirm).toHaveBeenCalledWith('Leave?')
    expect(event.defaultPrevented).toBe(true)
    link.remove()
  })

  it('does not block a clean form', () => {
    const confirm = vi.fn(() => false)
    vi.stubGlobal('confirm', confirm)
    render(<DirtyForm />)

    const link = document.createElement('a')
    link.href = '/somewhere'
    document.body.appendChild(link)
    const event = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.dispatchEvent(event)

    expect(confirm).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
    link.remove()
  })

  it('allows the link when the user confirms leaving', () => {
    const confirm = vi.fn(() => true)
    vi.stubGlobal('confirm', confirm)
    render(<DirtyForm />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    const link = document.createElement('a')
    link.href = '/somewhere'
    document.body.appendChild(link)
    const event = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.dispatchEvent(event)

    expect(confirm).toHaveBeenCalledWith('Leave?')
    expect(event.defaultPrevented).toBe(false)
    link.remove()
  })

  it('asks before an explicit same-tab link leaves a dirty form', () => {
    const confirm = vi.fn(() => false)
    vi.stubGlobal('confirm', confirm)
    render(<DirtyForm />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    const link = document.createElement('a')
    link.href = '/somewhere'
    link.target = '_self'
    document.body.appendChild(link)
    const event = new MouseEvent('click', { bubbles: true, cancelable: true })
    link.dispatchEvent(event)

    expect(confirm).toHaveBeenCalledWith('Leave?')
    expect(event.defaultPrevented).toBe(true)
    link.remove()
  })

  it('does not intercept a modified click that opens a new tab', () => {
    const confirm = vi.fn(() => false)
    vi.stubGlobal('confirm', confirm)
    render(<DirtyForm />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    const link = document.createElement('a')
    link.href = '/somewhere'
    document.body.appendChild(link)
    const event = new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true })
    link.dispatchEvent(event)

    expect(confirm).not.toHaveBeenCalled()
    expect(event.defaultPrevented).toBe(false)
    link.remove()
  })

  it('blocks a browser unload while dirty', () => {
    render(<DirtyForm />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)

    expect(event.defaultPrevented).toBe(true)
  })
})
