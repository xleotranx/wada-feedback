import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { toggleVoted } from './api/queries'
import { Linkify } from './components/text'
import { safeRedirect } from './router'
import { validateBoardSearch } from './routes/index'
import { parsePostId } from './routes/p.$postId'
import { signInTitle } from './routes/signin'

describe('toggleVoted (optimistic vote math)', () => {
  it('increments when adding a vote and decrements when removing it', () => {
    const start = { voted: false, votes: 17 }
    const added = toggleVoted(start)
    expect(added).toEqual({ voted: true, votes: 18 })
    expect(toggleVoted(added)).toEqual(start)
  })
})

describe('validateBoardSearch', () => {
  it('keeps only valid sort, status and non-empty query', () => {
    expect(validateBoardSearch({})).toEqual({})
    expect(validateBoardSearch({ sort: 'new', status: 'planned', q: '  csv ' })).toEqual({
      sort: 'new',
      status: 'planned',
      q: 'csv',
    })
    expect(validateBoardSearch({ sort: 'bogus', status: 'nope', q: '   ' })).toEqual({})
  })
})

describe('parsePostId', () => {
  it('parses the numeric prefix of /{id}-{slug}', () => {
    expect(parsePostId('42-dark-mode')).toBe(42)
    expect(parsePostId('7')).toBe(7)
    expect(() => parsePostId('not-a-number')).toThrow()
    expect(() => parsePostId('0')).toThrow()
  })
})

describe('Linkify', () => {
  it('turns plain URLs into safe external links without interpreting HTML', () => {
    render(<Linkify text="See https://example.com/docs, and <script>alert(1)</script>." />)
    const link = screen.getByRole('link', { name: 'https://example.com/docs' })
    expect(link.getAttribute('href')).toBe('https://example.com/docs')
    expect(link.getAttribute('rel')).toContain('noopener')
    expect(screen.getByText(/<script>alert\(1\)<\/script>/)).toBeTruthy()
  })
})

describe('signInTitle', () => {
  it('names the action the visitor was blocked on, and stays generic otherwise', () => {
    expect(signInTitle('idea')).toBe('Sign in to share your idea')
    expect(signInTitle('vote')).toBe('Sign in to vote')
    expect(signInTitle('comment')).toBe('Sign in to leave a comment')
    expect(signInTitle(undefined)).toBe('Sign in')
    expect(signInTitle('bogus')).toBe('Sign in')
  })
})

describe('safeRedirect', () => {
  it('allows only same-site non-API relative paths', () => {
    expect(safeRedirect('/new')).toBe('/new')
    expect(safeRedirect('/p/42-dark-mode')).toBe('/p/42-dark-mode')
    expect(safeRedirect('//evil.com')).toBeUndefined()
    expect(safeRedirect('/\\evil.com')).toBeUndefined()
    expect(safeRedirect('/api/auth/logout')).toBeUndefined()
    expect(safeRedirect('https://evil.com')).toBeUndefined()
  })
})
