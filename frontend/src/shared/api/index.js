import axios from 'axios'

// The Go backend is served by the Wails asset server on the page's own origin.
const apiClient = axios.create({
  baseURL: '/api',
  headers: { 'Content-Type': 'application/json' }
})

export default {
  getPlaylists(dir) {
    return apiClient.get('/playlists', { params: { dir } })
  },
  getPlaylistDetails(id, dir, cacheBust) {
    const params = { dir }
    if (cacheBust) {
      params._t = cacheBust
    }
    return apiClient.get(`/playlist/${encodeURIComponent(id)}`, { params })
  },
  clearPlaylistCache(id, dir) {
    return apiClient.delete(`/playlist/${encodeURIComponent(id)}/cache`, { params: { dir } })
  },
  searchVideos(query, dir) {
    return apiClient.get('/search', { params: { query, dir } })
  },
  getVideos(dir) {
    return apiClient.get('/videos', { params: { dir } })
  },
  // Used as <img>/<video> src: the backend redirects to its loopback media server.
  getFileUrl(path) {
    if (!path) return ''
    return `/api/file?path=${encodeURIComponent(path)}`
  }
}
