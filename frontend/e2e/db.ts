import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { TEST_DB_NAME } from './env'

// For the few things a spec cannot do through the API (a link that has run out of time): one statement on the test
// database of this slot, through the Postgres container the test stack runs in, as scripts/test-db.sh does. The
// user comes from the environment or the root .env, never from here; the dev database is refused.

function rootEnv(key: string): string | undefined {
  const file = path.resolve(process.cwd(), '../.env') // cwd is frontend/
  if (!fs.existsSync(file)) return undefined
  const line = fs.readFileSync(file, 'utf8').split('\n').reverse().find((l) => l.startsWith(`${key}=`))
  return line?.slice(key.length + 1).trim()
}

export function runOnTestDb(sql: string): void {
  const user = process.env.POSTGRES_USER || rootEnv('POSTGRES_USER')
  const devDb = process.env.POSTGRES_DB || rootEnv('POSTGRES_DB') || 'dgt_saas'
  if (!user) throw new Error('POSTGRES_USER is not set (environment or root .env)')
  if (!/^dgt_saas_test(_\d)?$/.test(TEST_DB_NAME) || TEST_DB_NAME === devDb) throw new Error(`refusing to write to database ${TEST_DB_NAME}`)
  execFileSync('docker', ['exec', '-i', process.env.PG_CONTAINER || 'dgt-postgres', 'psql', '-U', user, '-d', TEST_DB_NAME, '-v', 'ON_ERROR_STOP=1', '-q', '-c', sql], {
    stdio: ['ignore', 'ignore', 'inherit'],
  })
}

/** Makes the feedback link of an interview run out an hour ago (a link is valid for 7 days). */
export function expireFeedbackLink(interviewId: number): void {
  if (!Number.isInteger(interviewId)) throw new Error('interview id must be an integer')
  runOnTestDb(`UPDATE interviews SET feedback_token_expiry = now() - interval '1 hour' WHERE id = ${interviewId} AND feedback_token IS NOT NULL`)
}

/** Makes the link of an exam that was not started run out an hour ago (a link is valid for 7 days). */
export function expireExamLink(examId: number): void {
  if (!Number.isInteger(examId)) throw new Error('exam id must be an integer')
  runOnTestDb(`UPDATE written_exams SET token_expiry = now() - interval '1 hour' WHERE id = ${examId} AND started_at IS NULL AND status = 'sent'`)
}

/** Moves the deadline of an exam that is being answered to 10 minutes ago: past the 60 seconds the server allows after it. */
export function overrunExam(examId: number): void {
  if (!Number.isInteger(examId)) throw new Error('exam id must be an integer')
  runOnTestDb(`UPDATE written_exams SET deadline_at = now() - interval '10 minutes' WHERE id = ${examId} AND started_at IS NOT NULL AND status = 'sent'`)
}
