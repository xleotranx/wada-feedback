import { useEffect } from 'react'

/** Blocks browser unloads and in-app link clicks while a form has unsaved edits. */
export function useUnsavedChanges(dirty: boolean, message: string) {
  useEffect(() => {
    if (!dirty) return

    function onBeforeUnload(event: BeforeUnloadEvent) {
      event.preventDefault()
      event.returnValue = ''
    }

    function onLinkClick(event: MouseEvent) {
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      const target = event.target
      if (!(target instanceof Element)) return
      const link = target.closest('a')
      if (!link) return
      if (link.target && link.target !== '_self') return
      if (link.hasAttribute('download')) return
      const href = link.getAttribute('href') ?? ''
      if (href.startsWith('#') || href.startsWith('mailto:')) return
      if (link.origin !== window.location.origin) return
      if (typeof window.confirm === 'function' && !window.confirm(message)) {
        event.preventDefault()
        event.stopPropagation()
      }
    }

    // shortcut: browser Back inside the SPA bypasses this; add a router-level blocker when needed.
    window.addEventListener('beforeunload', onBeforeUnload)
    document.addEventListener('click', onLinkClick, true)
    return () => {
      window.removeEventListener('beforeunload', onBeforeUnload)
      document.removeEventListener('click', onLinkClick, true)
    }
  }, [dirty, message])
}
