package api

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Verifier checks submitted Solidity sources against deployed code. Compiling
// is delegated to a command (default: node verifier/compile.mjs, solc-js
// 0.8.28) that reads a JSON request on stdin. Verified contracts are stored
// as one JSON file per address in Dir; on a multi-machine deployment point Dir
// at shared storage or sync it, since each machine has its own database.
type Verifier struct {
	Cmd     []string
	Dir     string
	Timeout time.Duration
	sem     chan struct{}
}

func NewVerifier(cmd []string, dir string) (*Verifier, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Verifier{Cmd: cmd, Dir: dir, Timeout: 2 * time.Minute, sem: make(chan struct{}, 1)}, nil
}

type VerifyRequest struct {
	Sources   map[string]string `json:"sources"`
	Contract  string            `json:"contract"`
	Optimizer struct {
		Enabled bool `json:"enabled"`
		Runs    int  `json:"runs"`
	} `json:"optimizer"`
	EVMVersion string `json:"evmVersion"`
}

type compileResult struct {
	OK         bool            `json:"ok"`
	Error      string          `json:"error"`
	Compiler   string          `json:"compiler"`
	File       string          `json:"file"`
	Name       string          `json:"name"`
	ABI        json.RawMessage `json:"abi"`
	Deployed   string          `json:"deployed"`
	Immutables [][2]int        `json:"immutables"`
}

// VerifiedContract is what the explorer stores and serves.
type VerifiedContract struct {
	Address    string            `json:"address"`
	Name       string            `json:"name"`
	File       string            `json:"file"`
	Compiler   string            `json:"compiler"`
	Optimizer  map[string]any    `json:"optimizer"`
	EVMVersion string            `json:"evmVersion"`
	Match      string            `json:"match"` // full | partial (metadata hash differs)
	ABI        json.RawMessage   `json:"abi"`
	Sources    map[string]string `json:"sources"`
	VerifiedAt int64             `json:"verifiedAt"`
}

func (v *Verifier) path(addr string) string {
	return filepath.Join(v.Dir, strings.ToLower(addr)+".json")
}

func (v *Verifier) Load(addr string) (*VerifiedContract, error) {
	if v == nil {
		return nil, os.ErrNotExist
	}
	b, err := os.ReadFile(v.path(addr))
	if err != nil {
		return nil, err
	}
	var c VerifiedContract
	return &c, json.Unmarshal(b, &c)
}

func (v *Verifier) compile(ctx context.Context, req *VerifyRequest) (*compileResult, error) {
	select {
	case v.sem <- struct{}{}:
		defer func() { <-v.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, v.Timeout)
	defer cancel()
	in, _ := json.Marshal(req)
	cmd := exec.CommandContext(ctx, v.Cmd[0], v.Cmd[1:]...)
	cmd.Stdin = bytes.NewReader(in)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, errors.New("compiler failed: " + strings.TrimSpace(stderr.String()+" "+err.Error()))
	}
	var r compileResult
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		return nil, errors.New("compiler returned invalid output")
	}
	return &r, nil
}

// stripMetadata removes the CBOR metadata trailer solc appends to runtime code
// (its length is in the last two bytes) and returns code and trailer.
func stripMetadata(code []byte) ([]byte, []byte) {
	if len(code) < 2 {
		return code, nil
	}
	n := int(code[len(code)-2])<<8 | int(code[len(code)-1])
	if n+2 > len(code) || n == 0 {
		return code, nil
	}
	return code[:len(code)-n-2], code[len(code)-n-2:]
}

// matchCode compares on-chain runtime code with compiled code. Immutable
// values are written at deploy time, so those ranges are ignored.
func matchCode(onchain, compiled []byte, immutables [][2]int) string {
	if len(onchain) != len(compiled) {
		return ""
	}
	masked := append([]byte(nil), onchain...)
	for _, r := range immutables {
		if r[0] >= 0 && r[0]+r[1] <= len(masked) {
			copy(masked[r[0]:r[0]+r[1]], make([]byte, r[1]))
		}
	}
	if bytes.Equal(masked, compiled) {
		return "full"
	}
	a, _ := stripMetadata(masked)
	b, _ := stripMetadata(compiled)
	if len(a) > 0 && bytes.Equal(a, b) {
		return "partial"
	}
	return ""
}

func (s *Server) verifyContract(w http.ResponseWriter, r *http.Request) {
	if s.Verifier == nil {
		s.fail(w, http.StatusNotImplemented, "contract verification is not enabled on this server")
		return
	}
	addr := strings.ToLower(r.PathValue("addr"))
	if !reAddr.MatchString(addr) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	var req VerifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil || len(req.Sources) == 0 || req.Contract == "" {
		s.fail(w, http.StatusBadRequest, "need sources and contract name")
		return
	}
	if req.Optimizer.Runs <= 0 {
		req.Optimizer.Runs = 200
	}
	var code string
	if err := s.node.Call(r.Context(), &code, "eth_getCode", addr, "latest"); err != nil {
		s.internal(w, err)
		return
	}
	onchain, _ := hex.DecodeString(strings.TrimPrefix(code, "0x"))
	if len(onchain) == 0 {
		s.fail(w, http.StatusBadRequest, "no contract code at this address")
		return
	}
	res, err := s.Verifier.compile(r.Context(), &req)
	if err != nil {
		s.log.Warn("verification compile failed", "err", err)
		s.fail(w, http.StatusBadGateway, err.Error())
		return
	}
	if !res.OK {
		writeJSON(w, http.StatusUnprocessableEntity, cacheNone, map[string]any{"error": "compilation failed", "detail": res.Error})
		return
	}
	compiled, _ := hex.DecodeString(res.Deployed)
	match := matchCode(onchain, compiled, res.Immutables)
	if match == "" {
		writeJSON(w, http.StatusUnprocessableEntity, cacheNone, map[string]any{
			"error": "bytecode does not match", "detail": "the compiled runtime code differs from the code deployed at this address; check the compiler settings (optimizer, runs, EVM version) and the contract name",
			"onchainSize": len(onchain), "compiledSize": len(compiled)})
		return
	}
	vc := &VerifiedContract{Address: addr, Name: res.Name, File: res.File, Compiler: res.Compiler,
		Optimizer: map[string]any{"enabled": req.Optimizer.Enabled, "runs": req.Optimizer.Runs}, EVMVersion: req.EVMVersion,
		Match: match, ABI: res.ABI, Sources: req.Sources, VerifiedAt: time.Now().Unix()}
	if vc.EVMVersion == "" {
		vc.EVMVersion = "cancun"
	}
	b, _ := json.MarshalIndent(vc, "", " ")
	tmp := s.Verifier.path(addr) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		s.internal(w, err)
		return
	}
	if err := os.Rename(tmp, s.Verifier.path(addr)); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cacheNone, map[string]any{"ok": true, "match": match, "name": res.Name, "compiler": res.Compiler})
}

func (s *Server) contract(w http.ResponseWriter, r *http.Request) {
	addr := strings.ToLower(r.PathValue("addr"))
	if !reAddr.MatchString(addr) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	c, err := s.Verifier.Load(addr)
	if err != nil {
		s.fail(w, http.StatusNotFound, "contract source not verified")
		return
	}
	writeJSON(w, http.StatusOK, cacheAddress, c)
}

// contractCall runs a read-only eth_call against a verified contract; the UI
// encodes the call from the ABI.
func (s *Server) contractCall(w http.ResponseWriter, r *http.Request) {
	addr := strings.ToLower(r.PathValue("addr"))
	if !reAddr.MatchString(addr) {
		s.fail(w, http.StatusBadRequest, "expected a 20-byte address")
		return
	}
	if _, err := s.Verifier.Load(addr); err != nil {
		s.fail(w, http.StatusNotFound, "contract source not verified")
		return
	}
	var body struct {
		Data string `json:"data"`
		From string `json:"from"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil || !strings.HasPrefix(body.Data, "0x") {
		s.fail(w, http.StatusBadRequest, "need hex call data")
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	call := map[string]string{"to": addr, "data": body.Data}
	if reAddr.MatchString(body.From) {
		call["from"] = body.From
	}
	var out string
	if err := s.node.Call(ctx, &out, "eth_call", call, "latest"); err != nil {
		writeJSON(w, http.StatusOK, cacheNone, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cacheNone, map[string]any{"result": out})
}
