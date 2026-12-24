import { useCallback, useEffect, useState } from 'react';

/** 对话页的外观：跟随系统，或手动指定浅色 / 暗色 */
export type ThemePref = 'system' | 'light' | 'dark';
export type ResolvedTheme = 'light' | 'dark';

export const THEME_STORAGE_KEY = 'agent-chat-theme';
const DARK_QUERY = '(prefers-color-scheme: dark)';

export function normalizePref(value: unknown): ThemePref {
  return value === 'light' || value === 'dark' ? value : 'system';
}

export function resolveTheme(pref: ThemePref, systemDark: boolean): ResolvedTheme {
  if (pref === 'system') {
    return systemDark ? 'dark' : 'light';
  }
  return pref;
}

export function nextPref(pref: ThemePref): ThemePref {
  return pref === 'system' ? 'light' : pref === 'light' ? 'dark' : 'system';
}

function readPref(): ThemePref {
  try {
    return normalizePref(window.localStorage.getItem(THEME_STORAGE_KEY));
  } catch {
    return 'system';
  }
}

function systemPrefersDark(): boolean {
  return typeof window.matchMedia === 'function' && window.matchMedia(DARK_QUERY).matches;
}

/** 记住用户在对话页选的外观；选「跟随系统」时随系统明暗变化实时切换 */
export function useChatTheme() {
  const [pref, setPrefState] = useState<ThemePref>(readPref);
  const [systemDark, setSystemDark] = useState<boolean>(systemPrefersDark);

  useEffect(() => {
    if (typeof window.matchMedia !== 'function') {
      return;
    }
    const mq = window.matchMedia(DARK_QUERY);
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  const setPref = useCallback((next: ThemePref) => {
    setPrefState(next);
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, next);
    } catch {
      // 浏览器禁用本地存储时只在本次打开期间生效
    }
  }, []);

  const cycle = useCallback(() => setPref(nextPref(pref)), [pref, setPref]);

  return { pref, theme: resolveTheme(pref, systemDark), setPref, cycle };
}
