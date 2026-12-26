import { CapacitorSQLite, SQLiteConnection, type SQLiteDBConnection } from '@capacitor-community/sqlite'
import type { CaptureStore, PendingCapture } from '../../web/src/lib/platform'

const NAME = 'notax'
// O Android não lê linhas com mais de 2 MB; um XML grande em base64 passa disso.
const CHUNK = 500_000

const SCHEMA = `
CREATE TABLE IF NOT EXISTS preferences (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS captures (
  id TEXT PRIMARY KEY NOT NULL,
  server TEXT NOT NULL,
  user_id TEXT NOT NULL,
  workspace_id TEXT NOT NULL,
  type TEXT NOT NULL,
  name TEXT NOT NULL,
  created_at TEXT NOT NULL,
  error TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS capture_chunks (
  capture_id TEXT NOT NULL,
  position INTEGER NOT NULL,
  data TEXT NOT NULL,
  PRIMARY KEY (capture_id, position)
);`

export async function openDatabase(): Promise<SQLiteDBConnection> {
  const sqlite = new SQLiteConnection(CapacitorSQLite)
  // Se só a página recarregou, a conexão nativa continua aberta.
  await sqlite.checkConnectionsConsistency().catch(() => {})
  const exists = (await sqlite.isConnection(NAME, false)).result
  const db = exists ? await sqlite.retrieveConnection(NAME, false) : await sqlite.createConnection(NAME, false, 'no-encryption', 1, false)
  await db.open()
  await db.execute(SCHEMA)
  return db
}

export const preferences = (db: SQLiteDBConnection) => ({
  async get(key: string): Promise<string | null> {
    return (await db.query('SELECT value FROM preferences WHERE key = ?', [key])).values?.[0]?.value ?? null
  },
  async set(key: string, value: string | null) {
    if (value === null) await db.run('DELETE FROM preferences WHERE key = ?', [key])
    else await db.run('INSERT INTO preferences (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value', [key, value])
  },
})

export const captureStore = (db: SQLiteDBConnection): CaptureStore => ({
  async add(c, content) {
    const chunks = Array.from({ length: Math.ceil(content.length / CHUNK) }, (_, i) => content.slice(i * CHUNK, (i + 1) * CHUNK))
    await db.executeSet(
      [
        {
          statement: 'INSERT INTO captures (id, server, user_id, workspace_id, type, name, created_at, error) VALUES (?, ?, ?, ?, ?, ?, ?, ?)',
          values: [c.id, c.server, c.userId, c.workspaceId, c.type, c.name, c.createdAt, c.error],
        },
        ...chunks.map((data, i) => ({ statement: 'INSERT INTO capture_chunks (capture_id, position, data) VALUES (?, ?, ?)', values: [c.id, i, data] })),
      ],
      true,
    )
  },
  async list(server, userId) {
    const { values } = await db.query('SELECT * FROM captures WHERE server = ? AND user_id = ? ORDER BY id', [server, userId])
    return (values ?? []).map(
      (r): PendingCapture => ({
        id: r.id, server: r.server, userId: r.user_id, workspaceId: r.workspace_id, type: r.type, name: r.name, createdAt: r.created_at, error: r.error,
      }),
    )
  },
  async content(id) {
    const { values } = await db.query('SELECT data FROM capture_chunks WHERE capture_id = ? ORDER BY position', [id])
    return (values ?? []).map((r) => r.data).join('')
  },
  async setError(id, error) {
    await db.run('UPDATE captures SET error = ? WHERE id = ?', [error, id])
  },
  async remove(id) {
    await db.executeSet(
      [
        { statement: 'DELETE FROM capture_chunks WHERE capture_id = ?', values: [id] },
        { statement: 'DELETE FROM captures WHERE id = ?', values: [id] },
      ],
      true,
    )
  },
})
