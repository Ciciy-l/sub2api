import { expect,it } from 'vitest'
import { latencySpark } from '../latencySpark'
it('bridges only an interior one-slot gap and keeps real adjacent lines',()=>{
  const s = latencySpark([null,15,30,60,null,15,30,120,null])
  expect(s.solid.match(/M/g)).toHaveLength(4)
  expect(s.bridge.match(/M/g)).toHaveLength(1)
  expect(s.dots).toEqual([])
})
it('shows isolated observations without spanning a long gap',()=>{
  const s = latencySpark([0,null,null,5])
  expect(s.dots).toHaveLength(2)
  expect(s.solid+s.bridge).toBe('')
  expect(latencySpark([5]).dots).toEqual([{x:50,y:14}])
  expect(latencySpark([null,null])).toEqual({solid:'',bridge:'',dots:[]})
})
