import type { DraftEdit } from './api'

// 恢复副本与稿件文件分开存放。写入单个事务，系统中途回收进程时仍能读取上一次完整快照。
const store = 'edits'
let connection: Promise<IDBDatabase> | undefined

function database() {
  return (connection ??= new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open('aint-editor', 1)
    request.onupgradeneeded = () => request.result.createObjectStore(store)
    request.onerror = () => {
      connection = undefined
      reject(request.error ?? new Error('无法打开草稿恢复库'))
    }
    request.onsuccess = () => {
      const db = request.result
      db.onversionchange = () => {
        db.close()
        connection = undefined
      }
      resolve(db)
    }
  }))
}

function isEdit(value: unknown): value is DraftEdit {
  if (value === null || typeof value !== 'object') return false
  const edit = value as Partial<DraftEdit>
  return typeof edit.path === 'string' && typeof edit.base === 'string' && typeof edit.text === 'string'
}

export async function loadEdits(id: string): Promise<DraftEdit[]> {
  const db = await database()
  return new Promise((resolve, reject) => {
    const read = db.transaction(store).objectStore(store).get(id)
    read.onerror = () => reject(read.error ?? new Error('无法读取草稿恢复副本'))
    read.onsuccess = () => {
      const edits: unknown = read.result
      resolve(Array.isArray(edits) ? edits.filter(isEdit) : [])
    }
  })
}

export async function saveEdits(id: string, edits: DraftEdit[]) {
  const db = await database()
  return new Promise<void>((resolve, reject) => {
    const tx = db.transaction(store, 'readwrite', { durability: 'strict' })
    tx.oncomplete = () => resolve()
    tx.onabort = () => reject(tx.error ?? new Error('草稿恢复事务已中止'))
    const entries = tx.objectStore(store)
    if (edits.length) entries.put(edits, id)
    else entries.delete(id)
  })
}
