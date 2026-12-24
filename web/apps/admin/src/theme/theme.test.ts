import { describe, expect, it } from 'vitest';
import { normalizePref, resolveTheme } from './theme';

describe('全局外观', () => {
  it('没有记录或记录不认识时跟随系统', () => {
    expect(normalizePref(null)).toBe('system');
    expect(normalizePref('blue')).toBe('system');
    expect(normalizePref('dark')).toBe('dark');
    expect(normalizePref('light')).toBe('light');
  });

  it('跟随系统时按系统明暗决定', () => {
    expect(resolveTheme('system', true)).toBe('dark');
    expect(resolveTheme('system', false)).toBe('light');
  });

  it('手动指定时不受系统影响', () => {
    expect(resolveTheme('light', true)).toBe('light');
    expect(resolveTheme('dark', false)).toBe('dark');
  });
});
