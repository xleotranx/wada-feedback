import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { meQuery } from '../api/queries'
import { setLang } from '../i18n'
import { LanguageSwitch } from './LanguageSwitch'

describe('LanguageSwitch', () => {
  afterEach(() => {
    cleanup()
    setLang('en')
    localStorage.removeItem('lang')
  })

  it('moves the radio selection with arrow keys', async () => {
    const qc = new QueryClient()
    qc.setQueryData(meQuery.queryKey, { user: null, siteName: 'Acme' })
    render(
      <QueryClientProvider client={qc}>
        <LanguageSwitch compact />
      </QueryClientProvider>,
    )

    fireEvent.keyDown(screen.getByRole('radiogroup'), { key: 'ArrowRight' })
    await waitFor(() =>
      expect(screen.getByRole('radio', { name: 'Tiếng Việt' }).getAttribute('aria-checked')).toBe('true'),
    )
    expect(document.documentElement.lang).toBe('vi')
  })
})
