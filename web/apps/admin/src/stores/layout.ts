import { create } from 'zustand';
import { persist } from 'zustand/middleware';

interface LayoutState {
  collapsed: boolean;
  toggle: () => void;
}

/** 纯界面状态放 Zustand；接口数据放 TanStack Query */
export const useLayoutStore = create<LayoutState>()(
  persist(
    (set) => ({
      collapsed: false,
      toggle: () => set((state) => ({ collapsed: !state.collapsed })),
    }),
    { name: 'admin-layout' },
  ),
);
