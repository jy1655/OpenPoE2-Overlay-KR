import {test} from 'node:test'
import assert from 'node:assert/strict'
import {buildShop} from '../src/lib/regex/generator.ts'
import {stashChart} from '../src/lib/stashChart.ts'
import {reorder} from '../src/lib/patchCards.ts'

test('stash plots use elapsed time and leave gaps for absent tabs',()=>{
  const history=[0,1,4].map((At,i)=>({At,Ex:i,Tabs:i===1?[]:[{Name:'지도',Ex:0}]}))
  assert.deepEqual(stashChart(history,'').points.map(p=>p.x),[4,82,316])
  assert.equal(stashChart(history,'지도').path,'M4 76 M316 76')
  assert.deepEqual(stashChart([],'').points,[])
  assert.equal(stashChart(history.slice(0,1),'').points[0].x,160)
})

test('pinned cards move in both directions without losing other cards',()=>{
  const cards=['gem','item','passive']
  assert.deepEqual(reorder(cards,0,2),['item','passive','gem'])
  assert.deepEqual(reorder(cards,2,0),['passive','gem','item'])
  assert.deepEqual(reorder(cards,-1,0),cards)
  assert.deepEqual(cards,['gem','item','passive'])
})

test('starred bilingual patterns take priority and report omissions',()=>{
  const row={en:'# to maximum Life',ko:'생명력 최대치 #'}
  for(const [lang,sample] of [['ko','생명력 최대치 +68'],['en','+68 to maximum Life']]){
    const names=['x'.repeat(245),'A (B)']
    const result=buildShop([row,row],names,lang)
    const regex=new RegExp(result.text.slice(1,-1),'i')
    assert.ok(regex.test(sample))
    assert.ok(regex.test('A (B)'))
    assert.deepEqual(result.omitted,[names[0]])
    assert.ok(result.text.length<=250)
  }
  assert.deepEqual(buildShop([{en:'new modifier',ko:''}],[],'ko'),{text:'',omitted:['new modifier']})
  assert.equal(buildShop([],['a'.repeat(248)],'en').text.length,250)
})
