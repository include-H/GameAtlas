import { describe, expect, it } from 'vitest'

import { resolveAssetUrl, withAssetWidth, withOriginalWebp } from './asset-url'

describe('asset-url helpers', () => {
  it('returns the original path for non-asset paths', () => {
    expect(resolveAssetUrl('/images/logo.png')).toBe('/images/logo.png')
  })

  it('keeps asset paths relative', () => {
    expect(resolveAssetUrl('/assets/cover.png')).toBe('/assets/cover.png')
  })

  it('appends width query to /assets paths only', () => {
    expect(withAssetWidth('/assets/game/cover.jpg', 480)).toBe('/assets/game/cover.jpg?w=480')
    expect(withAssetWidth('/assets/game/cover.jpg')).toBe('/assets/game/cover.jpg')
    expect(withAssetWidth('/images/cover.jpg', 480)).toBe('/images/cover.jpg')
    expect(withAssetWidth('data:image/png;base64,abc', 480)).toBe('data:image/png;base64,abc')
    expect(withAssetWidth('/assets/game/cover.jpg', 0)).toBe('/assets/game/cover.jpg')
    expect(withAssetWidth('/assets/game/cover.jpg?w=960', 480)).toBe('/assets/game/cover.jpg?w=480')
    expect(withAssetWidth('/assets/game/cover.jpg?x=1&w=960', 480)).toBe('/assets/game/cover.jpg?x=1&w=480')
  })

  it('requests an original-width WebP for /assets paths only', () => {
    expect(withOriginalWebp('/assets/game/cover.jpg')).toBe('/assets/game/cover.jpg?w=orig')
    expect(withOriginalWebp('/assets/game/cover.jpg?x=1')).toBe('/assets/game/cover.jpg?x=1&w=orig')
    expect(withOriginalWebp('/assets/game/cover.jpg?w=480')).toBe('/assets/game/cover.jpg?w=orig')
    expect(withOriginalWebp('/images/cover.jpg')).toBe('/images/cover.jpg')
    expect(withOriginalWebp('')).toBe('')
  })

})
