/** 后端时间是 ISO 字符串（2026-12-14T11:56:21），表格里显示成 2026-12-14 11:56:21 */
export function formatDateTime(value: string | null | undefined): string {
  return value ? value.replace('T', ' ').slice(0, 19) : '-';
}
