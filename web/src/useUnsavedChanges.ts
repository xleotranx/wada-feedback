import { useEffect } from 'react'

export function useUnsavedChanges(dirty: boolean, message: string) {
  useEffect(() => {
    if (!dirty) return
    const onBeforeUnload = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = '' }
    const onLinkClick = (e: MouseEvent) => {
      if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || !(e.target instanceof Element)) return
      const link = e.target.closest('a')
      if (!link || (link.target && link.target !== '_self') || link.hasAttribute('download')) return
      const href = link.getAttribute('href') ?? ''
      if (href.startsWith('#') || href.startsWith('mailto:') || link.origin !== window.location.origin) return
      if (typeof window.confirm === 'function' && !window.confirm(message)) { e.preventDefault(); e.stopPropagation() }
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    document.addEventListener('click', onLinkClick, true)
    return () => { window.removeEventListener('beforeunload', onBeforeUnload); document.removeEventListener('click', onLinkClick, true) }
  }, [dirty, message])
}
