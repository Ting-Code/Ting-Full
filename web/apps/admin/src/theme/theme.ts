import { useCallback, useEffect } from 'react';
import { create } from 'zustand';

/** 外观偏好：跟随系统，或手动指定浅色 / 暗色 */
export type ThemePref = 'system' | 'light' | 'dark';
/** 实际生效的外观 */
export type ResolvedTheme = 'light' | 'dark';

/** antd CSS 变量挂载的 class，与 index.html 里 <html> 上的 class 一致 */
export const ANTD_CSS_VAR_KEY = 'admin-theme';

export const THEME_STORAGE_KEY = 'admin-theme';
/** 之前只在 Agent 对话页用的记录，读到后沿用，避免升级后选择丢失 */
const LEGACY_STORAGE_KEY = 'agent-chat-theme';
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

export function readPref(): ThemePref {
  try {
    const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (stored !== null) {
      return normalizePref(stored);
    }
    return normalizePref(window.localStorage.getItem(LEGACY_STORAGE_KEY));
  } catch {
    return 'system';
  }
}

function systemPrefersDark(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia(DARK_QUERY).matches
  );
}

/** 把实际外观写到 <html data-theme>，CSS 变量据此切换 */
export function applyTheme(theme: ResolvedTheme) {
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-theme', theme);
  }
}

type ThemeState = {
  pref: ThemePref;
  systemDark: boolean;
  setPref: (pref: ThemePref) => void;
  setSystemDark: (dark: boolean) => void;
};

export const useThemeStore = create<ThemeState>((set) => ({
  pref: typeof window === 'undefined' ? 'system' : readPref(),
  systemDark: systemPrefersDark(),
  setPref: (pref) => {
    set({ pref });
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, pref);
    } catch {
      // 浏览器禁用本地存储时只在本次打开期间生效
    }
  },
  setSystemDark: (systemDark) => set({ systemDark }),
}));

/**
 * 全局主题：默认跟随系统，系统明暗变化时实时跟随；手动选择会记住。
 * 在应用根部调用一次，负责同步 <html data-theme>。
 */
export function useTheme() {
  const { pref, systemDark, setPref, setSystemDark } = useThemeStore();
  const theme = resolveTheme(pref, systemDark);

  useEffect(() => {
    if (typeof window.matchMedia !== 'function') {
      return;
    }
    const mq = window.matchMedia(DARK_QUERY);
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, [setSystemDark]);

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  const set = useCallback((next: ThemePref) => setPref(next), [setPref]);

  return { pref, theme, setPref: set };
}
