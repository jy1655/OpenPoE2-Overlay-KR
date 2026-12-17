// What a hide asks about is settled before the question: by the time the
// player answers, another item may be in the window.
export async function settled<T>(entry: () => T, asks: boolean, ask: () => Promise<boolean>): Promise<T | null> {
  const chosen = entry()
  return !asks || (await ask()) ? chosen : null
}
