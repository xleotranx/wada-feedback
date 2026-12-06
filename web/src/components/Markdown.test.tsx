import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { Markdown } from './Markdown'
import { Linkify } from './text'

afterEach(cleanup)

describe('Markdown', () => {
  it('renders the supported subset as React nodes', () => {
    render(
      <Markdown
        text={
          '# Heading\n\n**Bold** and *italic* with `code`.\n\n- one\n- two\n\n> quote\n\n```go\nfmt.Println("hi")\n```\n\n[site](https://example.com) <script>alert(1)</script>'
        }
      />,
    )

    expect(screen.getByRole('heading', { name: 'Heading' })).toBeTruthy()
    expect(screen.getByText('Bold').tagName).toBe('STRONG')
    expect(screen.getByText('italic').tagName).toBe('EM')
    expect(screen.getByText('code').tagName).toBe('CODE')
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(document.querySelector('blockquote')?.textContent).toBe('quote')
    expect(document.querySelector('pre code')?.textContent).toBe('fmt.Println("hi")')
    expect(screen.getByRole('link', { name: 'site' }).getAttribute('href')).toBe('https://example.com')
    expect(document.querySelector('script')).toBeNull()
    expect(screen.getByText(/<script>alert\(1\)<\/script>/)).toBeTruthy()
  })

  it('does not nest anchors in a link label', () => {
    const { container } = render(<Markdown text="[https://a.example](https://b.example)" />)
    const links = screen.getAllByRole('link')
    expect(links).toHaveLength(1)
    expect(links[0]!.getAttribute('href')).toBe('https://b.example')
    expect(container.querySelectorAll('a a')).toHaveLength(0)
  })

  it('leaves non-http links as text', () => {
    render(<Markdown text="[click](javascript:alert(1))" />)
    expect(screen.queryByRole('link')).toBeNull()
    expect(screen.getByText(/javascript:alert/)).toBeTruthy()
  })

  it('accepts an uppercase HTTP scheme', () => {
    render(<Markdown text="[site](HTTPS://example.com)" />)
    expect(screen.getByRole('link', { name: 'site' }).getAttribute('href')).toBe('HTTPS://example.com')
  })

  it('keeps parentheses inside a markdown link', () => {
    render(<Markdown text="[Wikipedia](https://en.wikipedia.org/wiki/Foo_(bar))" />)
    expect(screen.getByRole('link', { name: 'Wikipedia' }).getAttribute('href')).toBe(
      'https://en.wikipedia.org/wiki/Foo_(bar)',
    )
  })

  it('auto-links bare URLs and keeps raw HTML inert', () => {
    render(<Markdown text="See https://example.com and <b>not bold</b>." />)
    expect(screen.getByRole('link', { name: 'https://example.com' })).toBeTruthy()
    expect(screen.getByText(/<b>not bold<\/b>/)).toBeTruthy()
  })
})

describe('Linkify', () => {
  it('keeps balanced URL parentheses and drops prose punctuation', () => {
    render(<Linkify text="See (https://en.wikipedia.org/wiki/Foo_(bar))." />)
    expect(screen.getByRole('link', { name: 'https://en.wikipedia.org/wiki/Foo_(bar)' })).toBeTruthy()
  })
})
