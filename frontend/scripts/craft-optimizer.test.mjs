import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { optimize } from '../public/craft/optimizer.mjs';
import { compare } from '../public/craft/compare.mjs';
import { targetOf, fastRunner } from '../public/craft/simulate.mjs';
import { createItem } from '../public/craft/engine.mjs';

const read = name => JSON.parse(readFileSync(new URL('../public/craft/data/'+name,import.meta.url)));
const rules=read('currency-rules.source.json');
const row=(name,affix,weight)=>({ name,text:name,source_id:name,tier:1,weight,affix,pool:'normal',
  families:[name],ranges:[],required_ilvl:1,tags:[],spawn_tags:[] });
const hit=row('wanted','Prefix',1), miss=row('miss','Prefix',3), suffix=row('suffix','Suffix',4);
const defaults={ item:createItem(), data:{mods:[hit,miss],options:{ItemClassesCode:'Gloves'}},
  targets:[targetOf(hit)], rules, omens:{},specials:{},prices:{transmute:1},basePrice:0,budgets:[0,1,2,3,4] };
const near=(x,y,error=1e-9)=>assert.ok(Math.abs(x-y)<=error, x+' vs '+y);
test('geometric hits, paid and free base, and stopped expected spend',()=>{
  for (const basePrice of [0,2]) {
    const r=optimize({...defaults,basePrice});
    assert.equal(r.limit,undefined);
    near(r.cost,4+3*basePrice);
    for (const point of r.curve) {
      const n=Math.floor((point.budget+basePrice)/(1+basePrice));
      near(point.probability,1-0.75**n);
      near(point.spend,(1-0.75**n)*4+(n?basePrice*3*(1-0.75**(n-1)):0));
    }
  }
});
test('independent sides require both hits and optimize over every priced comparison method',()=>{
  const badSuffix=row('other','Suffix',4);
  const input={...defaults,data:{...defaults.data,mods:[hit,miss,suffix,badSuffix]},
    targets:[targetOf(hit),targetOf(suffix)],prices:{transmute:1,aug:1},basePrice:2,budgets:[1,2]};
  const r=optimize(input);
  // Prefix success = 1/4, suffix success = 1/2, in either draw order.
  near(r.curve[1].probability,1/8);
  const firstHit=5/12;
  near(r.cost,(1+firstHit+2*(1-1/8))/(1/8));
  for (const fixed of compare(input).filter(r=>r.cost!=null)) assert.ok(r.cost<=fixed.cost+1e-9);
});
test('full action set dominates comparison on owned and fresh items, including paid replicas and omens',()=>{
  const id='omen-of-sinistral-exaltation';
  for (const item of [defaults.item,{...defaults.item,rarity:'Rare',mods:[suffix]}]) {
    const input={...defaults,item,data:{...defaults.data,mods:[hit,miss,suffix]},omens:{[id]:rules[id]},
      prices:{transmute:1,aug:2,regal:3,exalted:1,chaos:2,[id]:1},basePrice:4,replicaPrice:3};
    const r=optimize(input);
    assert.ok(Number.isFinite(r.cost));
    for (const fixed of compare(input).filter(r=>r.cost!=null)) assert.ok(r.cost<=fixed.cost+1e-9);
  }
});
test('real gloves Chaos transitions agree with seeded simulator inside five binomial standard errors',()=>{
  const data=read('Gloves_str.mods.json');
  const item={...createItem(),rarity:'Rare',mods:[data.mods.find(m=>m.pool==='normal'&&m.affix==='Prefix')]};
  const target=targetOf(data.mods.find(m=>m.pool==='normal'&&m.affix==='Suffix'&&m.required_ilvl===1));
  const input={...defaults,item,data,targets:[target],basePrice:null,prices:{chaos:2},budgets:[2]};
  const r=optimize(input);
  assert.equal(r.limit,undefined);
  const p=r.curve[0].probability;
  near(r.cost,2/p);
  const fixed = compare(input).filter(method=>method.cost!=null);
  assert.ok(fixed.some(method=>method.chaos));
  for (const method of fixed) assert.ok(r.cost<=method.cost+1e-9);
  const run=fastRunner(item,data,rules.chaos,{},target);
  let seed=29341, hits=0;
  const rng=()=>((seed=(Math.imul(seed,1664525)+1013904223)>>>0)/2**32);
  const n=20000;
  for(let i=0;i<n;i++) if(!run(rng,1).capped) hits++;
  near(hits/n,p,5*Math.sqrt(p*(1-p)/n));
});
test('limits, missing weights, dead ends and already complete are explicit',()=>{
  assert.equal(optimize(defaults,{stateLimit:1}).limit,'stateCap');
  assert.equal(optimize(defaults,{timeMs:0}).limit,'timeout');
  const dead=optimize({...defaults,basePrice:null});
  assert.equal(dead.cost,null);near(dead.curve[1].probability,0.25);
  const bad=optimize({...defaults,data:{...defaults.data,mods:[hit,{...miss,weightNote:{kind:'unknown'}}]}});
  assert.ok(bad.excluded.weights.includes('transmute'));assert.equal(bad.cost,null);
  const complete=optimize({...defaults,item:{...defaults.item,mods:[hit]}});
  near(complete.cost,0);near(complete.curve[0].probability,1);
});

test('budget policy can guarantee success while unlimited policy prefers cheaper retries',()=>{
  const id='perfect-example';
  const ess={...hit,pool:'perfect_essence',name:'Guaranteed'};
  const item={...defaults.item,rarity:'Rare',mods:[miss]};
  const input={...defaults,item,basePrice:null,prices:{chaos:0.1,[id]:0.5},
    specials:{[id]:{operation:'essence',name:ess.name,pool:ess.pool,removes:true,beforeRarity:['Rare']}},
    data:{...defaults.data,mods:[hit,miss,ess]},budgets:[0,0.2,0.3,0.5]};
  const r=optimize(input);
  near(r.cost,0.4);
  assert.deepEqual(r.policy[0].ids,['chaos']);
  near(r.curve[2].probability,1-0.75**3);
  near(r.curve[3].probability,1);
  near(r.curve[3].spend,0.5);
  for(const fixed of compare(input).filter(r=>r.cost!=null)) assert.ok(r.cost<=fixed.cost+1e-9);
});

test('free reveal choices use their actual offers and never spend on an already successful item',()=>{
  const pending={...miss,unrevealed:true,pool:'desecrated'};
  const item={...defaults.item,rarity:'Rare',mods:[pending],reveal:{index:0,choices:[miss,hit]}};
  const r=optimize({...defaults,item,prices:{},basePrice:null,budgets:[0]});
  near(r.cost,0);near(r.curve[0].probability,1);
  assert.deepEqual(r.policy[0].ids,['pick1']);
});

test('two-add omen preserves family blocking and the price of both materials',()=>{
  const id='omen-of-greater-exaltation';
  const input={...defaults,item:{...defaults.item,rarity:'Rare'},basePrice:null,
    prices:{exalted:1,[id]:0},omens:{[id]:rules[id]},budgets:[1]};
  const r=optimize(input);
  near(r.cost,1);near(r.curve[0].probability,1);
  assert.deepEqual(r.policy[0].ids,['exalted',id]);
});

test('a zero-price stochastic craft can retry until success even with zero budget',()=>{
  const item={...defaults.item,rarity:'Rare',mods:[miss]};
  const r=optimize({...defaults,item,prices:{chaos:0},basePrice:null,budgets:[0]});
  near(r.cost,0);near(r.curve[0].probability,1);near(r.curve[0].spend,0);
});

test('rare geometric target remains accurate across a paid two-state retry cycle',()=>{
  const weight=1e-12;
  const r=optimize({...defaults,basePrice:2,budgets:[0,1],data:{...defaults.data,mods:[{...hit,weight},{...miss,weight:1}]}});
  const p=weight/(1+weight);
  near(r.cost/((1+2*(1-p))/p),1,1e-12);
  near(r.curve[1].probability/p,1,1e-12);
});
