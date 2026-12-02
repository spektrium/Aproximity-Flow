<script setup lang="ts">
defineProps<{ name: string; size?: number }>()

const paths: Record<string, string> = {
  dashboard: 'M3 3h7v9H3z M14 3h7v5h-7z M14 12h7v9h-7z M3 16h7v5H3z',
  folder: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
  pipeline: 'M5 3v12m14-6v10M5 11h6a4 4 0 0 0 4-4V5m-8 12H3v4h4zM13 1h4v4h-4zM17 5h4v4h-4z',
  runners: 'M4 4h16v6H4z M4 14h16v6H4z M8 7h.01 M8 17h.01 M12 7h4 M12 17h4',
  box: 'm12 3 8 4.5v9L12 21l-8-4.5v-9L12 3z M4 7.5l8 4.5 8-4.5 M12 12v9 M8 5.2l8 4.6',
  calendar: 'M4 6h16v15H4z M8 3v6 M16 3v6 M4 11h16',
  plug: 'M8 3v5m8-5v5M6 8h12v3a6 6 0 0 1-12 0z M12 17v4',
  settings: 'M4 6h16 M4 12h16 M4 18h16 M8 4v4 M16 10v4 M10 16v4',
  workspace: 'M3 5h7v14H3z M14 5h7v14h-7z M10 8h4m-4 8h4',
  users: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2m20 0v-2a4 4 0 0 0-3-4M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0zm4-4a4 4 0 0 1 0 8',
  health: 'M2 12h4l3-7 5 14 3-7h5',
  database: 'M4 6a8 3 0 1 0 16 0 8 3 0 1 0-16 0zm0 0v12a8 3 0 0 0 16 0V6M4 12a8 3 0 0 0 16 0',
  help: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0z M9 9a3 3 0 0 1 6 0c0 2-3 2-3 5m0 3h.01',
  check: 'm5 12 4 4L19 6',
  clock: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0z M12 6v6l4 2',
  play: 'm8 5 12 7-12 7z',
  pause: 'M9 5v14m6-14v14',
  slash: 'M20 4 4 20',
  close: 'm6 6 12 12M18 6 6 18',
  chevron: 'm9 6 6 6-6 6',
  down: 'm6 9 6 6 6-6',
  left: 'm15 6-6 6 6 6',
  arrow: 'M4 12h15m-6-6 6 6-6 6',
  menu: 'M4 6h16M4 12h16M4 18h16',
  refresh: 'M20 7a8 8 0 1 0 1 8m-1-12v5h-5',
  plus: 'M12 5v14M5 12h14',
  minus: 'M5 12h14',
  fit: 'M9 4H4v5m11-5h5v5M4 15v5h5m11-5v5h-5',
  search: 'M16 10a6 6 0 1 1-12 0 6 6 0 0 1 12 0zm-2 4 6 6',
  download: 'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
  copy: 'M8 8h12v12H8z M16 8V4H4v12h4',
  key: 'M15 4a5 5 0 1 0 4 8L22 9v-3h-3l-2 2',
  dots: 'M5 12h.01m7 0h.01m7 0h.01',
  code: 'm8 6-6 6 6 6m8-12 6 6-6 6m-2-15-4 18',
  branch: 'M6 8v8m12-8c0 5-6 5-12 5m3-8a3 3 0 1 1-6 0 3 3 0 0 1 6 0zm12 0a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM9 19a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
}
</script>

<template>
  <svg
    :width="size ?? 16"
    :height="size ?? 16"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.7"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path :d="paths[name] ?? paths.help" />
  </svg>
</template>
