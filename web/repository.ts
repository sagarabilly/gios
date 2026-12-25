import { execFileSync } from 'node:child_process'

// Where this copy of the source lives, for the link on the About page: known to
// GitHub's own builds, and otherwise the address git would push to.
export function repository(env: Record<string, string | undefined>, remote: () => string): string {
  let at = env.GITHUB_REPOSITORY ? `https://github.com/${env.GITHUB_REPOSITORY}` : ''
  try {
    at ||= remote()
  } catch {
    return '' // no git, or no remote yet
  }
  const m = /^(?:https:\/\/(?:[^@/]*@)?|git@|ssh:\/\/git@)github\.com[:/]([\w.-]+)\/([\w.-]+?)(?:\.git)?\/?$/.exec(at.trim())
  return m ? `https://github.com/${m[1]}/${m[2]}` : ''
}
export const remote = () => execFileSync('git', ['remote', 'get-url', 'origin'], { cwd: new URL('.', import.meta.url), encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
