import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { useSearchParams } from './router'

function QueryProbe() {
  return <span data-testid="params">{JSON.stringify(useSearchParams())}</span>
}

describe('useSearchParams', () => {
  afterEach(() => {
    cleanup()
    window.history.pushState({}, '', '/')
  })

  it('decodes once and keeps reserved characters and nested escapes intact', () => {
    window.history.pushState({}, '', '/?q=R%26D&redirect=%2F%3Fq%3Da%2526b')
    render(<QueryProbe />)
    expect(screen.getByTestId('params').textContent).toBe(
      JSON.stringify({ q: 'R&D', redirect: '/?q=a%26b' }),
    )
  })
})
