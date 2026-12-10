import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { SpeedTile } from './insights'

afterEach(cleanup)

describe('SpeedTile', () => {
  it('shows no data instead of a fake zero', () => {
    render(<SpeedTile label="Median first response" hours={0} samples={0} />)
    expect(screen.getByText('—')).toBeTruthy()
    expect(screen.getByText('No data yet')).toBeTruthy()
  })

  it('formats hours, days, and the singular sample count', () => {
    const { rerender } = render(<SpeedTile label="Median first response" hours={5} samples={3} />)
    expect(screen.getByText('5h')).toBeTruthy()
    expect(screen.getByText('3 ideas measured')).toBeTruthy()

    rerender(<SpeedTile label="Median time to ship" hours={48} samples={1} />)
    expect(screen.getByText('2d')).toBeTruthy()
    expect(screen.getByText('1 idea measured')).toBeTruthy()
  })
})
