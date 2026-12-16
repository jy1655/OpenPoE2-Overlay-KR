// Tells the app how tall a box over the game is, so that its window is no
// taller and can be dragged to the game's lower edge.
import { AppService } from '../../bindings/poe2filter/internal/app'

export function boxFit(node: HTMLElement, box: string) {
  const tell = () => void AppService.FitBox(box, Math.ceil(node.offsetHeight))
  tell()
  const observer = new ResizeObserver(tell)
  observer.observe(node)
  // A window put away draws nothing, and nothing tells the observer; what
  // the box says may change there all the same.
  const changes = new MutationObserver(tell)
  changes.observe(node, { childList: true, subtree: true, characterData: true })
  return {
    destroy() {
      observer.disconnect()
      changes.disconnect()
    },
  }
}
