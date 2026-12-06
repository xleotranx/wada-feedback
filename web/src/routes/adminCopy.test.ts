import { afterEach, describe, expect, it, vi } from 'vitest'
import { copyText } from './admin'

const originalExecCommand = document.execCommand

describe('copyText', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    document.execCommand = originalExecCommand
  })

  it('uses the clipboard when it is available', async () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined)
    await copyText('<script src="/widget.js" defer></script>')
    expect(write).toHaveBeenCalledWith('<script src="/widget.js" defer></script>')
  })

  it('falls back to a selection copy when clipboard access is denied', async () => {
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'))
    const exec = vi.fn(() => true)
    document.execCommand = exec

    await copyText('snippet')

    expect(exec).toHaveBeenCalledWith('copy')
    expect(document.querySelector('textarea[readonly]')).toBeNull()
  })

  it('rejects when neither clipboard path works', async () => {
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'))
    document.execCommand = vi.fn(() => false)

    await expect(copyText('snippet')).rejects.toThrow('copy_failed')
  })
})
