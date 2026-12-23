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
  ui_theme: string
  always_on_top: boolean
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
          IsAlwaysOnTop(): Promise<boolean>
          SetAlwaysOnTop(on: boolean): Promise<void>
          ToggleAlwaysOnTop(): Promise<boolean>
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
          CreateNewTitle(title: string, content: string): Promise<SaveResult>
          DeleteDocumentByTitle(title: string): Promise<SaveResult>
          ImportContent(title: string, content: string, kind: string, reverse: boolean): Promise<SaveResult>
          SearchDocuments(query: string, scope: string): Promise<SearchHit[]>
          GetDocument(id: string): Promise<DocView>
          GetDocumentByTitle(title: string): Promise<DocView>
          ListRecentTitles(limit: number): Promise<string[]>
          TestConnection(): Promise<string>
        }
      }
    }
    runtime?: {
      EventsOn(event: string, cb: (...args: unknown[]) => void): () => void
      WindowMinimise?(): void
      Quit?(): void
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
  IsAlwaysOnTop: () => app().IsAlwaysOnTop(),
  SetAlwaysOnTop: (on: boolean) => app().SetAlwaysOnTop(on),
  ToggleAlwaysOnTop: () => app().ToggleAlwaysOnTop(),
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
  CreateNewTitle: (title: string, content: string) => app().CreateNewTitle(title, content),
  DeleteDocumentByTitle: (title: string) => app().DeleteDocumentByTitle(title),
  ImportContent: (title: string, content: string, kind: string, reverse: boolean) =>
    app().ImportContent(title, content, kind, reverse),
  SearchDocuments: (query: string, scope = 'title') => app().SearchDocuments(query, scope),
  GetDocument: (id: string) => app().GetDocument(id),
  GetDocumentByTitle: (title: string) => app().GetDocumentByTitle(title),
  ListRecentTitles: (limit = 15) => app().ListRecentTitles(limit),
  TestConnection: () => app().TestConnection(),
}

export type { Caps, Cfg, SaveResult, SearchHit, DocView }
