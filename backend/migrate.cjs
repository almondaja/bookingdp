// Helper sekali pakai: jalankan migrasi + seed ke Neon via node (pg).
const { Client } = require('pg')
const fs = require('fs')

const url = process.env.DATABASE_URL
if (!url) { console.error('DATABASE_URL kosong'); process.exit(1) }

async function main() {
  const c = new Client({ connectionString: url })
  await c.connect()
  const sql = fs.readFileSync('migrations/0001_init.sql', 'utf8')
  await c.query(sql)
  console.log('Migrasi OK')
  await c.end()
}
main().catch(e => { console.error(e.message); process.exit(1) })
