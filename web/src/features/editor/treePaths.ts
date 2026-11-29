export function parentFolder(path: string) {
  return path.slice(0, Math.max(0, path.lastIndexOf('/')))
}

export function containsPath(folder: string, path: string) {
  return path === folder || path.startsWith(folder + '/')
}

export function movedPath(source: string, folder: string) {
  const name = source.slice(source.lastIndexOf('/') + 1)

  return folder ? folder + '/' + name : name
}
