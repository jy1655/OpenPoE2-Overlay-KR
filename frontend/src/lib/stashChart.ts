type Scan = {At:number; Ex:number; Tabs?:{Name:string; Ex:number}[]|null}

export function stashChart(history:Scan[], tab:string) {
  const values=history.map(s=>tab ? s.Tabs?.find(t=>t.Name===tab)?.Ex : s.Ex)
  const peak=values.reduce<number>((max,v)=>Math.max(max,v??0),0)
  const start=history[0]?.At??0
  const span=(history.at(-1)?.At??start)-start
  const points=values.flatMap((value,i)=>{
    if(value==null)return []
    const at=history[i].At
    return [{value,at,x:span?4+312*(at-start)/span:160,y:76-72*value/(peak||1),start:values[i-1]==null}]
  })
  return {peak,points,path:points.map(p=>(p.start?'M':'L')+p.x+' '+p.y).join(' ')}
}
