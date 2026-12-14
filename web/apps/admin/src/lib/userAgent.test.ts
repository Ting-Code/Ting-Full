import { describe, expect, it } from 'vitest';
import { describeUserAgent } from './userAgent';

describe('describeUserAgent', () => {
  it('Edge 的 UA 里也有 Chrome 字样，要先认 Edge', () => {
    const ua =
      'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0';

    expect(describeUserAgent(ua)).toBe('Edge 143 · Windows');
  });

  it('iPhone 的 UA 里也有 Mac OS X，要先认 iOS', () => {
    const ua =
      'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';

    expect(describeUserAgent(ua)).toBe('Safari 18 · iOS');
  });

  it('命令行工具没有系统信息', () => {
    expect(describeUserAgent('curl/8.5.0')).toBe('curl 8.5.0');
  });

  it('空值显示占位符', () => {
    expect(describeUserAgent(null)).toBe('-');
    expect(describeUserAgent('')).toBe('-');
  });

  it('认不出的浏览器归为其他', () => {
    expect(describeUserAgent('SomeBot/1.0')).toBe('其他');
  });
});
