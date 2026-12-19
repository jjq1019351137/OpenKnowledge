/* Lightweight bindings; `wails generate` can replace these later. */

type Caps = {
  tray: boolean
  global_hotkey: boolean
  floating_ball: boolean
  clipboard_read: boolean
  background_tray: boolean
  notes: string
}

type Cfg = {
  server_url: string
  api_key: string
  show_ball: boolean
  layout_mode: string
  glass_enabled: boolean
  glass_blur: boolean
  opacity: number
  reverse_append: boolean
}

type SaveResult = {
  ok: boolean
  document_id?: string
  message: string
  created?: boolean
}

type SearchHit = {
  id: string
  title: string
  type: string
  snippet?: string
}

type DocView = {
  id: string
  title: string
  type: string
  content: string
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: {
          GetCapabilities(): Promise<Caps>
          GetConfig(): Promise<Cfg>
          SaveConfig(cfg: Cfg): Promise<void>
          ApplyAppearance(): Promise<void>
          GetLayoutMode(): Promise<string>
          ApplyLayoutMode(mode: string): Promise<void>
          IsBallMode(): Promise<boolean>
          EnterBallMode(): Promise<void>
          ExitBallMode(): Promise<void>
          ToggleBallMode(): Promise<void>
          ExpandBall(): Promise<void>
          ShowMainWindow(): Promise<void>
          ShowQuickSearch(): Promise<void>
          HideWindow(): Promise<void>
          ReadClipboard(): Promise<string>
          SaveClipboard(): Promise<SaveResult>
          CreateOrMark(title: string, content: string, markTarget: string, markLevel: number): Promise<SaveResult>
          ImportContent(title: string, content: string, kind: string, reverse: boolean): Promise<SaveResult>
          SearchDocuments(query: string): Promise<SearchHit[]>
          GetDocument(id: string): Promise<DocView>
          TestConnection(): Promise<string>
        }
      }
    }
    runtime?: {
      EventsOn(event: string, cb: (...args: unknown[]) => void): () => void
    }
  }
}

function app() {
  const a = window.go?.main?.App
  if (!a) throw new Error('Wails runtime 不可用（请用 wails dev/build 启动）')
  return a
}

export const Desktop = {
  GetCapabilities: () => app().GetCapabilities(),
  GetConfig: () => app().GetConfig(),
  SaveConfig: (cfg: Cfg) => app().SaveConfig(cfg),
  ApplyAppearance: () => app().ApplyAppearance(),
  GetLayoutMode: () => app().GetLayoutMode(),
  ApplyLayoutMode: (mode: string) => app().ApplyLayoutMode(mode),
  IsBallMode: () => app().IsBallMode(),
  EnterBallMode: () => app().EnterBallMode(),
  ExitBallMode: () => app().ExitBallMode(),
  ToggleBallMode: () => app().ToggleBallMode(),
  ExpandBall: () => app().ExpandBall(),
  ShowQuickSearch: () => app().ShowQuickSearch(),
  HideWindow: () => app().HideWindow(),
  ReadClipboard: () => app().ReadClipboard(),
  SaveClipboard: () => app().SaveClipboard(),
  CreateOrMark: (title: string, content: string, markTarget: string, markLevel: number) =>
    app().CreateOrMark(title, content, markTarget, markLevel),
  ImportContent: (title: string, content: string, kind: string, reverse: boolean) =>
    app().ImportContent(title, content, kind, reverse),
  SearchDocuments: (query: string) => app().SearchDocuments(query),
  GetDocument: (id: string) => app().GetDocument(id),
  TestConnection: () => app().TestConnection(),
}

export type { Caps, Cfg, SaveResult, SearchHit, DocView }
