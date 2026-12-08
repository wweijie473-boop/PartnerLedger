import assert from 'node:assert/strict'
import test from 'node:test'
import { projectTodoRows } from '../src/channel/domain.js'

test('项目待办按状态分组，各组按目标日期升序排列，缺日期的放最后', () => {
  const projects = [
    { id: '1', stage: 'completed', dueDate: '2027-03-01' },
    { id: '2', stage: 'requested', isTodo: true },
    { id: '3', stage: 'supplied', isTodo: true, dueDate: '2027-06-01' },
    { id: '4', stage: 'completed', dueDate: '' },
    { id: '5', stage: 'inquired', isTodo: false, dueDate: '2027-01-01' },
    { id: '6', stage: 'completed', dueDate: '2027-02-01' },
    { id: '7', stage: 'requested', isTodo: true, dueDate: '2027-04-01' },
    { id: '8', stage: 'requested', isTodo: true, dueDate: '2027-04-01' },
  ]

  assert.deepEqual(projectTodoRows(projects).map(project => project.id), ['7', '8', '3', '2', '6', '1', '4'])
  assert.deepEqual(projects.map(project => project.id), ['1', '2', '3', '4', '5', '6', '7', '8'])
})
