// A settings window edits a local copy. Send changed leaves so concurrent
// writes from another window (including nested whisper preferences) survive.
export function settingsChanges(before: object, after: object): Record<string, unknown> {
  const changes: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(after)) {
    const prior = Reflect.get(before, key)
    if (JSON.stringify(prior) === JSON.stringify(value)) continue
    changes[key] = prior && value && typeof value === 'object' && !Array.isArray(value)
      ? settingsChanges(prior, value)
      : value
  }
  return changes
}
