export function selectTarget<T extends { name: string }>(slots: T[] | null | undefined, remembered: string) {
  return slots?.find(slot => slot.name === remembered) ?? slots?.[0]
}
