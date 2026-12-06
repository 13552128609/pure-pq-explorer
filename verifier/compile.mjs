// Compile submitted Solidity sources with solc-js and print the named
// contract's ABI and runtime bytecode as JSON. Used by pqexplorer's
// POST /api/contracts/{addr}/verify; reads the request from stdin.
//
// stdin:  {"sources":{"Token.sol":"..."}, "contract":"Token", "optimizer":{"enabled":true,"runs":200}, "evmVersion":"cancun"}
// stdout: {"ok":true, "compiler":"0.8.28+commit…", "file":"Token.sol", "name":"Token", "abi":[…],
//          "deployed":"6080…", "immutables":[[start,len],…], "metadata":"…"}  or  {"ok":false,"error":"…"}
import solc from 'solc'

const chunks = []
for await (const c of process.stdin) chunks.push(c)
const out = (o) => process.stdout.write(JSON.stringify(o))
let req
try { req = JSON.parse(Buffer.concat(chunks).toString('utf8')) } catch { out({ ok: false, error: 'bad request JSON' }); process.exit(0) }

const sources = Object.fromEntries(Object.entries(req.sources || {}).map(([k, v]) => [k, { content: String(v) }]))
if (!Object.keys(sources).length) { out({ ok: false, error: 'no sources' }); process.exit(0) }
const input = {
  language: 'Solidity',
  sources,
  settings: {
    optimizer: { enabled: !!req.optimizer?.enabled, runs: Number(req.optimizer?.runs ?? 200) },
    evmVersion: req.evmVersion || 'cancun',
    outputSelection: { '*': { '*': ['abi', 'evm.deployedBytecode.object', 'evm.deployedBytecode.immutableReferences', 'metadata'] } },
  },
}
// No import callback: every imported file must be included in "sources".
const res = JSON.parse(solc.compile(JSON.stringify(input)))
const errors = (res.errors || []).filter((e) => e.severity === 'error')
if (errors.length) { out({ ok: false, error: errors.map((e) => e.formattedMessage || e.message).join('\n').slice(0, 4000) }); process.exit(0) }

const want = String(req.contract || '')
const [wantFile, wantName] = want.includes(':') ? want.split(':') : ['', want]
for (const [file, cs] of Object.entries(res.contracts || {})) {
  if (wantFile && file !== wantFile) continue
  for (const [name, c] of Object.entries(cs)) {
    if (name !== wantName) continue
    const imm = []
    for (const refs of Object.values(c.evm.deployedBytecode.immutableReferences || {})) for (const r of refs) imm.push([r.start, r.length])
    out({ ok: true, compiler: solc.version(), file, name, abi: c.abi, deployed: c.evm.deployedBytecode.object, immutables: imm, metadata: c.metadata })
    process.exit(0)
  }
}
out({ ok: false, error: `contract ${want} not found in the compiled sources` })
