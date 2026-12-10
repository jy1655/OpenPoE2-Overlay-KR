import { craftGraph } from './optimizer-model.mjs';
import { cheapest, budgetSweep } from './optimizer-solve.mjs';

export function optimize(input, { stateLimit=1200, timeMs=10000, onProgress=()=>{} }={}) {
  let states=0, phase='model', nextUpdate=0;
  const start=performance.now(), excluded=new Map(), result={};
  function tick(size) {
    if (size != null) states=size;
    const now=performance.now();
    if (now-start>timeMs) throw new Error('timeout');
    if (now>=nextUpdate) { onProgress({phase,states}); nextUpdate=now+150; }
  }
  try {
    const { graph, goal, states: descriptions } = craftGraph(input,{ limit:stateLimit,tick,
      exclude(reason,id) {
        if (!excluded.has(reason)) excluded.set(reason,new Set());
        excluded.get(reason).add(id);
      } });
    states=graph.length;
    phase='solve';
    const { cost, policy }=cheapest(graph,goal,tick);
    result.cost=cost;
    result.policy=descriptions.map((s,i) => ({ ...s, ids:policy[i]?.ids, next:policy[i]?.to, goal:i===goal }));
    phase='budget';
    const budgets=input.budgets ?? [0,1,2,4,8,16,32,64];
    Object.assign(result,budgetSweep(graph,goal,budgets,tick));
  } catch (e) {
    if (!['timeout','stateCap','budgetCap','numeric'].includes(e.message)) throw e;
    result.limit=e.message;
  }
  return { ...result,states,phase,excluded:Object.fromEntries([...excluded].map(([k,v])=>[k,[...v]])) };
}
