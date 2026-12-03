import test from 'node:test'
import assert from 'node:assert/strict'
import { garage, models } from '../src/garage/store.js'

function memory(){
    const data=new Map()
    return {get length(){return data.size},key:i=>Array.from(data.keys())[i],
        getItem:k=>data.get(k)??null,setItem:(k,v)=>data.set(k,String(v))}
}

test('车型配色可独立收藏，重新进入后恢复当前车辆',()=>{
    const storage=memory(), first=garage(storage)
    for(const model of Object.keys(models)){
        first.save({model,body:'#65ba91',roof:'#ffffff'})
        first.save({model,body:'#122c58',roof:'#202020'})
    }
    const next=garage(storage)
    assert.equal(next.list().length,Object.keys(models).length*2)
    assert.equal(next.current().body,'#122c58')
    next.save(next.list()[0])
    assert.deepEqual(first.current(),next.list()[0])
    next.select(null)
    assert.equal(first.current(),null)
    assert.equal(first.list().length,Object.keys(models).length*2)
})

test('损坏的本地数据回退到原车',()=>{
    const storage=memory(), db=garage(storage)
    assert.throws(()=>db.save({model:'unknown',body:'#ffffff',roof:'#ffffff'}))
    assert.equal(db.current(),null)
    db.save({model:Object.keys(models)[0],body:'#112233',roof:'#ffeedd'})
    for(let i=0;i<storage.length;i++)storage.setItem(storage.key(i),'bad data')
    assert.equal(db.current(),null)
    assert.deepEqual(db.list(),[])
})
