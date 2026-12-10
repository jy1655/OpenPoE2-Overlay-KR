// A proper starting policy reaches the goal almost surely. Repeatedly remove
// states whose paths to the goal require taking a risk of irreversible failure.
function properPolicy(graph, goal, tick) {
  let safe = graph.map(() => true);
  for (;;) {
    const reached = new Set([goal]), policy = [];
    let before;
    do {
      tick();
      before = reached.size;
      graph.forEach((actions, i) => {
        if (reached.has(i) || !safe[i]) return;
        const a = actions.find(a => a.to.every(([j]) => safe[j]) && a.to.some(([j]) => reached.has(j)));
        if (a) { reached.add(i); policy[i] = a; }
      });
    } while (before !== reached.size);
    if (safe.filter(Boolean).length === reached.size) return { safe, policy };
    safe = safe.map((_,i) => reached.has(i));
  }
}

// Solve (I - P)V = r for a proper policy by sparse Gaussian elimination.
// Keep positive transition and exit masses throughout elimination. Computing
// each pivot from them avoids cancellation on rare hits, including multi-state
// retry cycles whose return probability is almost one.
function evaluate(policy, reward, tick) {
  const n = policy.length;
  if (policy.every(a => !a?.to.length)) return Float64Array.from(policy,a => a?.[reward] ?? 0);
  const rows = Array.from({length:n}, (_,i) => {
    const a = policy[i], coeff = new Map();
    let exit = a ? a.exit : 1;
    for (const [j,p] of a?.to || []) {
      if (!policy[j]) exit += p;
      else if (j !== i) coeff.set(j,p);
    }
    return { exit, diag:0, coeff, rhs: a?.[reward] ?? 0 };
  });
  for (let i=0;i<n;i++) {
    tick();
    const pivot = rows[i];
    pivot.diag = pivot.exit;
    for (const p of pivot.coeff.values()) pivot.diag += p;
    if (!(pivot.diag > 0)) throw new Error('numeric');
    for (let j=i+1;j<n;j++) {
      const row = rows[j], entry = row.coeff.get(i);
      if (!entry) continue;
      row.coeff.delete(i);
      const scale = entry / pivot.diag;
      row.rhs += scale * pivot.rhs;
      row.exit += scale * pivot.exit;
      for (const [k,v] of pivot.coeff) {
        if (k !== j) row.coeff.set(k,(row.coeff.get(k) || 0)+scale*v);
      }
    }
  }
  const value = new Float64Array(n);
  for (let i=n-1;i>=0;i--) {
    let v = rows[i].rhs;
    for (const [j,p] of rows[i].coeff) v += p*value[j];
    value[i] = v/rows[i].diag;
    if (!Number.isFinite(value[i])) throw new Error('numeric');
  }
  return value;
}
const dot = (a, v) => a.to.reduce((sum,[j,p]) => sum+p*v[j],0);
const greater = (x,y) => x-y > 1e-12*Math.max(Math.abs(x),Math.abs(y),1e-15);

export function cheapest(graph, goal, tick) {
  if (goal == null) return { policy: [], cost: null };
  const { safe, policy } = properPolicy(graph, goal, tick);
  const actions = graph.map((list,i) => safe[i] ? list.filter(a => a.to.every(([j]) => safe[j])) : []);
  for (const list of actions) for (const a of list) a.exit = 0;
  policy.length = graph.length;
  for (;;) {
    const v = evaluate(policy,'cost',tick);
    let changed = false;
    actions.forEach((list,i) => {
      let best = 0;
      for (const a of list) {
        if (a === policy[i]) continue;
        let advantage = a.cost, scale = a.cost;
        for (const [j,p] of a.to) {
          const delta = p*(v[j]-v[i]);
          advantage += delta;
          scale += Math.abs(delta);
        }
        if (best-advantage > 1e-12*scale) { best = advantage; policy[i] = a; changed = true; }
      }
    });
    if (!changed) return { cost:safe[0] ? v[0] : null, policy };
  }
}

// Keep decimal quotes in integer units for affordability comparisons, including
// combinations of fractional quotes. Sweep only reachable remaining balances.
function decimal(n) {
  const [mantissa, exponent] = String(n).toLowerCase().split('e');
  const digits = mantissa.split('.');
  return [BigInt(digits.join('')), Number(exponent || 0) - (digits[1]?.length || 0)];
}
export function budgetSweep(graph, goal, budgets, tick, limit=60000) {
  const numbers = new Set(budgets);
  for (const list of graph) for (const a of list) for (const n of a.parts) numbers.add(n);
  const exp = Math.min(0,...[...numbers].map(n => decimal(n)[1]));
  const units = n => { const [v,e] = decimal(n); return v * 10n**BigInt(e-exp); };
  for (const list of graph) for (const a of list) a.units = a.parts.reduce((v,n) => v+units(n),0n);
  const layers = new Map(), queue = [];
  function register(s,b) {
    if (!layers.has(b)) layers.set(b,new Map());
    const layer = layers.get(b);
    if (layer.has(s)) return;
    if (queue.length >= limit) throw new Error('budgetCap');
    layer.set(s,{ index:layer.size, prob:0, spend:0 });
    queue.push([s,b]);
  }
  budgets.forEach(b => register(0,units(b)));
  for (let i=0;i<queue.length;i++) {
    tick();
    const [s,b] = queue[i];
    for (const a of graph[s]) if (a.units <= b) for (const [j] of a.to) register(j,b-a.units);
  }
  for (const b of [...layers.keys()].sort((x,y) => x<y?-1:1)) {
    tick();
    const layer = layers.get(b), nodes = [...layer.keys()];
    const options = nodes.map(s => graph[s].filter(a => a.units<=b).map(a => {
      const action = { to:[], exit:0, prob:0, spend:a.cost };
      for (const [j,p] of a.to) {
        const next = layers.get(b-a.units).get(j);
        if (a.units===0n && j!==goal) action.to.push([next.index,p]);
        else {
          action.exit += p;
          action.prob += p*(j===goal ? 1 : next.prob);
          action.spend += p*next.spend;
        }
      }
      return action;
    }));
    // Start with stopping. Strict lexicographic improvements preserve a proper
    // policy even for a free restart or reveal at the same remaining balance.
    const policy = Array(nodes.length).fill(null);
    for (;;) {
      const p = evaluate(policy,'prob',tick), c = evaluate(policy,'spend',tick);
      let changed = false;
      options.forEach((list,i) => {
        let bestP=p[i], bestC=c[i];
        for (const a of list) {
          const q=a.prob+dot(a,p), spend=a.spend+dot(a,c);
          if (greater(q,bestP) || (!greater(bestP,q) && greater(bestC,spend))) {
            policy[i]=a; bestP=q; bestC=spend; changed=true;
          }
        }
      });
      if (!changed) {
        for (const [s,v] of layer) { v.prob=s===goal?1:p[v.index]; v.spend=c[v.index]; }
        break;
      }
    }
  }
  const curve = budgets.map(budget => {
    const { prob, spend } = layers.get(units(budget)).get(0);
    return { budget, probability: Math.min(1,prob), spend };
  });
  const front = curve.filter((x,i) => !curve.some((y,j) => j!==i && y.spend<=x.spend && y.probability>=x.probability &&
    (y.spend<x.spend || y.probability>x.probability || j<i)));
  return { curve, front };
}
