const container = document.getElementById('root')!
const overlay = document.getElementById('loading')!

let busyLocks = 0
let loadingActive = false

function syncOverlay() {
  const locked = loadingActive || busyLocks > 0
  container.inert = locked
  overlay.hidden = !locked
}

export function getRootContainer(): HTMLElement {
  return container
}

export function beginAppLoad() {
  loadingActive = true
  syncOverlay()
}

export async function endAppLoad(animateEntrance: boolean) {
  if (animateEntrance) {
    overlay.classList.add('opening')
    await Promise.allSettled(
      overlay.getAnimations({ subtree: true })
        .filter(animation => animation instanceof CSSTransition)
        .map(animation => animation.finished)
    )
  }
  overlay.className = ''
  loadingActive = false
  syncOverlay()
}

export function acquireBusyOverlay(): () => void {
  busyLocks++
  syncOverlay()
  let released = false
  return () => {
    if (released) return
    released = true
    busyLocks = Math.max(0, busyLocks - 1)
    syncOverlay()
  }
}
