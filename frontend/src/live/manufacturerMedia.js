const assetURL = /^\/api\/media\/([0-9a-f]{32})$/

export function manufacturerPreviewPath(url) {
  const id = assetURL.exec(url || '')?.[1]
  return id ? '/api/manufacturer-media/' + id : ''
}

export function imageThumbnail(url) {
  return assetURL.test(url || '') ? url + '?size=thumb' : url
}
