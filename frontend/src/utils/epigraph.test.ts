import { describe, expect, it } from 'vitest'

import { classifyEpigraphLine } from './epigraph'

// 判据与 WikiAltas lib/epigraph.ts 对齐：看"这行是不是中文"，不是"是不是拉丁"。
describe('classifyEpigraphLine', () => {
  it('classifies pure English lines as en (small text)', () => {
    expect(classifyEpigraphLine('In my restless dreams, I see that town...')).toBe('en')
    expect(classifyEpigraphLine("Tom Clancy's Splinter Cell")).toBe('en')
    expect(classifyEpigraphLine('WHO THREATENS THE NATION')).toBe('en')
  })

  it('classifies pure Chinese lines as cn (large text)', () => {
    expect(classifyEpigraphLine('名单上的名字越来越少，')).toBe('cn')
    expect(classifyEpigraphLine('谁威胁国家，谁进名单。')).toBe('cn')
  })

  it('regression: mixed line starting with English is cn, not en', () => {
    expect(classifyEpigraphLine('Sam Fisher 依然更激进了，')).toBe('cn')
  })

  it('regression: mixed line with more ASCII letters than CJK chars is cn', () => {
    expect(classifyEpigraphLine('Fourth Echelon 的规则只有一条：')).toBe('cn')
  })

  it('classifies Japanese lines as en even though they contain kanji', () => {
    // 假名优先级高于汉字：日文原文要降到小字（bug②：曾被当大字放大）
    expect(classifyEpigraphLine('ルシス王家の人間としてこのレギスの息子として——')).toBe('en')
    expect(classifyEpigraphLine('常に胸を張れ')).toBe('en')
  })

  it('classifies other non-Chinese scripts as en', () => {
    expect(classifyEpigraphLine('Список имён всё короче')).toBe('en')
    expect(classifyEpigraphLine('Ο κατάλογος μικραίνει')).toBe('en')
    expect(classifyEpigraphLine('리스트는 점점 짧아진다')).toBe('en')
  })

  it('classifies lines without letters as cn', () => {
    expect(classifyEpigraphLine('……')).toBe('cn')
    expect(classifyEpigraphLine('42')).toBe('cn')
    expect(classifyEpigraphLine('')).toBe('cn')
  })
})
