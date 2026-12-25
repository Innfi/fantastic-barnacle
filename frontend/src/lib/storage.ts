export function storage(): Storage | undefined {
  try {
    return window.localStorage
  } catch {
    return undefined // blocked by browser privacy settings
  }
}
