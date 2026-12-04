import { Browser } from '@wailsio/runtime'

// External links (video descriptions, uploader pages) open in the system
// browser. WebView2 would otherwise open target="_blank" in a bare popup
// window and navigate the app away on a plain link.
export default e => {
  if (e.defaultPrevented || (e.button !== 0 && e.button !== 1)) return
  const link = e.target.closest?.('a[href]')
  if (!link) return

  const href = link.getAttribute('href')
  if (!/^(https?:|mailto:)/i.test(href)) return
  e.preventDefault()
  Browser.OpenURL(href).catch(err => console.error('[OpenURL]', err))
}
