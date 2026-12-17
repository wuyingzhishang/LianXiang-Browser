async (items, removals) => {
  if (location.href !== 'chrome://bookmarks/' || !globalThis.chrome?.bookmarks) return 'loading'
  const api = chrome.bookmarks
  const [root] = await api.getTree()
  const bar = root.children.find(n => n.folderType === 'bookmarks-bar' && !n.syncing)
    || root.children.find(n => n.id === '1')
  if (!bar) throw new Error('Missing bookmarks bar')

  const key = raw => {
    try { return new URL(raw).href } catch { return raw.trim() }
  }
  const norm = value => (value || '').trim().toLowerCase()
  const folderParts = path => (path || '').split(/[\\/]/).map(norm).filter(Boolean)
  const samePath = (left, right) => left.length === right.length && left.every((part, index) => part === right[index])

  const urls = new Set()
  function collect(node) {
    if (node.url) urls.add(key(node.url))
    node.children?.forEach(collect)
  }
  collect(root)

  // Chrome 书签 API 不暴露 guid，只能按 URL、标题和书签栏下的分组路径匹配本应用写入的条目。
  let removed = 0
  let removeFailed = 0
  const rules = new Map()
  for (const { Name: title, URL: url, Folder: path } of removals || []) {
    if (!title || !url) continue
    rules.set(key(url), { title: norm(title), path: folderParts(path) })
  }
  const targets = []
  function scan(node, ancestors) {
    if (node.url) {
      const rule = rules.get(key(node.url))
      if (rule && norm(node.title) === rule.title && samePath(ancestors, rule.path)) {
        targets.push(node.id)
        urls.delete(key(node.url))
      }
      return
    }
    const next = ancestors.concat(norm(node.title))
    for (const child of node.children || []) scan(child, next)
  }
  for (const child of bar.children || []) scan(child, [])
  for (const id of targets) {
    try {
      await api.remove(id)
      removed++
    } catch {
      removeFailed++
    }
  }

  let added = 0
  let failed = 0
  for (const { Name: title, URL: url, Folder: path } of items) {
    if (!title || !url || urls.has(key(url))) continue
    try {
      let parent = bar
      for (const name of path.split(/[\\/]/).map(s => s.trim()).filter(Boolean)) {
        let folder = parent.children.find(n => !n.url && n.title.trim().toLowerCase() === name.toLowerCase())
        if (!folder) {
          folder = await api.create({ parentId: parent.id, title: name })
          folder.children = []
          parent.children.push(folder)
        }
        parent = folder
      }
      const created = await api.create({ parentId: parent.id, title, url })
      urls.add(key(created.url))
      added++
    } catch {
      failed++
    }
  }
  return { added, failed, removed, removeFailed }
}
