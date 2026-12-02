import { rm } from 'node:fs/promises'
import { resolve } from 'node:path'

export const authState = resolve('.e2e-auth.json')

export default async function cleanup() {
  await rm(authState, { force: true })
}
