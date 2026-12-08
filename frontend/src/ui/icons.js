import {
  Activity, ArrowDown, ArrowLeft, ArrowRight, ArrowUp, ArrowUpRight, Box, BriefcaseBusiness, Building2, Check, ChevronDown,
  ChevronRight, CircleAlert, ClipboardList, Clock3, Copy, FileText, Folder, Gauge, Info, Layers3, LoaderCircle, LogOut,
  Ellipsis, MessageSquare, Mic, Moon, PackageCheck, PanelLeft, PanelLeftClose, Paperclip, Pause, Pencil, Play, Plus,
  Printer, Search, Settings, ShieldAlert, ShieldCheck, Square, SquarePen, Store, Sun, Trash2, Truck, Users, Workflow, Menu, X, Zap,
} from 'lucide-vue-next'
import UiAiIcon from './UiAiIcon.vue'

// Use the same name for the same meaning across pages.
export const icons = Object.freeze({
  ai: UiAiIcon,
  workflow: Workflow, overview: Gauge, catalog: Layers3, request: ClipboardList,
  quote: FileText, order: PackageCheck, delivery: Truck, product: Box,
  dealer: Store, vendor: Building2, customer: BriefcaseBusiness, activity: Activity,
  add: Plus, search: Search, back: ArrowLeft, forward: ArrowRight, 'send-up': ArrowUp, 'arrow-down': ArrowDown,
  folder: Folder, 'new-chat': SquarePen, chat: MessageSquare, copy: Copy,
  'sidebar-open': PanelLeft, 'sidebar-close': PanelLeftClose, trash: Trash2,
  moon: Moon, sun: Sun, settings: Settings, more: Ellipsis, edit: Pencil, 'shield-check': ShieldCheck,
  attach: Paperclip, print: Printer, team: Users, zap: Zap,
  menu: Menu, close: X, pause: Pause, play: Play, mic: Mic, stop: Square,
  'open-detail': ArrowUpRight, 'chevron-right': ChevronRight, 'chevron-down': ChevronDown,
  'sign-out': LogOut, check: Check, time: Clock3, info: Info, error: CircleAlert, permission: ShieldAlert, loading: LoaderCircle,
})
