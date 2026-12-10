export function reorder<T>(cards:T[], from:number, to:number):T[] {
  if(from<0 || from>=cards.length || to<0 || to>=cards.length || from===to)return cards
  const next=[...cards]
  next.splice(to,0,next.splice(from,1)[0])
  return next
}
