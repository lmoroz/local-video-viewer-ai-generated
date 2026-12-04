import { WindowService } from '@bindings/github.com/lmoroz/local-video-viewer-ai-generated/internal/desktop'

// Middle click on an in-app link opens its route in a new window.
export default e => {
  if (e.button !== 1) return
  const link = e.target.closest('a')
  if (!link) return

  const href = link.getAttribute('href')
  if (href?.startsWith('#')) {
    e.preventDefault()
    WindowService.OpenWindow(href.slice(1)).catch(err => console.error('[OpenWindow]', err))
  }
}
