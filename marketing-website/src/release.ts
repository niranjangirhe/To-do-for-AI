export const REPO_URL = 'https://github.com/niranjangirhe/To-do-for-AI'
export const LICENSE_URL = `${REPO_URL}/blob/main/LICENSE`
export const RELEASES_URL = `${REPO_URL}/releases`
export const LATEST_RELEASE_URL = `${REPO_URL}/releases/latest`

export const VERSION = __APP_VERSION__
export const RELEASE_NOTES_URL = `${REPO_URL}/releases/tag/v${VERSION}`

export const MAC_FILENAME = `To-do-for-AI-${VERSION}.dmg`
export const WINDOWS_FILENAME = `To-do-for-AI-${VERSION}-windows-setup.exe`

export const MAC_DOWNLOAD_URL = `${REPO_URL}/releases/download/v${VERSION}/${MAC_FILENAME}`
export const WINDOWS_DOWNLOAD_URL = `${REPO_URL}/releases/download/v${VERSION}/${WINDOWS_FILENAME}`

export type Platform = 'mac' | 'windows' | 'other'

export function detectPlatform(): Platform {
  if (typeof navigator === 'undefined') return 'other'
  const ua = navigator.userAgent
  if (/Windows/i.test(ua)) return 'windows'
  if (/Macintosh|Mac OS X/i.test(ua) && !/iPhone|iPad|iPod/i.test(ua)) return 'mac'
  return 'other'
}
