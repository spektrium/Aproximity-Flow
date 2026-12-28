<script setup lang="ts">
import {
  Activity, ArrowDown, ArrowLeftRight, ArrowRight, ArrowUp, Ban, Boxes, CalendarDays, Check,
  ChevronDown, ChevronLeft, ChevronRight, CircleHelp, Clock3, CodeXml, Copy, Database, Download,
  Ellipsis, ExternalLink, FileCode, Folder, GitBranch, GitCommitHorizontal, GitFork, KeyRound, LayoutDashboard,
  List, ListChecks, ListOrdered, LoaderCircle, Maximize, Menu, Minimize, Minus, Network, Package, PanelsTopLeft, PanelLeftClose,
  PanelLeftOpen, Pause, Pencil, Play, Plug, Plus, Rocket, RotateCw, Scaling, Search, Server, Settings, Terminal, Trash2,
  User, Users, Webhook, Workflow, WrapText, X,
} from '@lucide/vue'

defineProps<{ name: string; size?: number }>()
const icons = {
  dashboard: LayoutDashboard, folder: Folder, pipeline: Workflow, runners: Server, box: Package,
  calendar: CalendarDays, plug: Plug, settings: Settings, workspace: PanelsTopLeft, users: Users,
  health: Activity, database: Database, help: CircleHelp, check: Check, clock: Clock3, play: Play,
  pause: Pause, slash: Ban, close: X, chevron: ChevronRight, down: ChevronDown, left: ChevronLeft,
  arrow: ArrowRight, menu: Menu, refresh: RotateCw, plus: Plus, minus: Minus, scan: Scaling, fit: Maximize, search: Search,
  download: Download, copy: Copy, key: KeyRound, dots: Ellipsis, code: CodeXml, branch: GitBranch,
  commit: GitCommitHorizontal, person: User, webhook: Webhook, rocket: Rocket, list: List, numbers: ListOrdered, steps: ListChecks,
  graph: Network, file: FileCode, terminal: Terminal, minimize: Minimize, up: ArrowUp, bottom: ArrowDown,
  wrap: WrapText, switch: ArrowLeftRight, external: ExternalLink, loading: LoaderCircle,
  edit: Pencil, trash: Trash2, layers: Boxes, fork: GitFork, collapse: PanelLeftClose, expand: PanelLeftOpen,
}
</script>

<template>
  <component
    :is="icons[name as keyof typeof icons] ?? CircleHelp"
    :size="size ?? 16"
    :stroke-width="1.75"
    aria-hidden="true"
  />
</template>
