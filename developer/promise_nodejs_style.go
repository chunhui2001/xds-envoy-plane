package developer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"xds-envoy-plane/pkg/httpx"
	"xds-envoy-plane/pkg/promise"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/utils"
)

const (
	ethJSONRPCURL     = "http://127.0.0.1:29545"
	ethBeaconURL      = "http://127.0.0.1:29052/eth/v1/beacon/headers/head"
	keeshContractsDir = "/Users/keesh/workspace/trufflesuite/keesh_box_testnet/contracts"
)

type ethNodeHeight struct {
	Source string `json:"source"`
	Height uint64 `json:"height"`
	Hex    string `json:"hex,omitempty"`
	Root   string `json:"root,omitempty"`
}

// DemoPromise 演示 promise 包的用法：New + Await、同一 Promise 多次等待、All、Race、Resolve、Reject。
func DemoPromise(c *request.Context) {
	ctx := c.Request.Context()

	// New：后台跑任务；Await：等到结果。同一 Promise 可被多方等待（in-flight 去重）。
	shared := promise.New(ctx, utils.Delayed("shared", 40*time.Millisecond))
	first, err := shared.Await(ctx)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	again, err := shared.Await(ctx)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// All：并发查执行层块高和 Beacon head slot（对应 Promise.all）。
	keeshStatus, err := promise.All(
		promise.New(ctx, fetchJSONRPCHeight),
		promise.New(ctx, fetchBeaconHead),
	).Await(ctx)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// All：并发查已部署合约的部署者、区块号、交易哈希。
	specs, err := listKeeshContracts()

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	contractPs := make([]*promise.Promise[contractDeploy], 0, len(specs))

	for _, spec := range specs {
		contractPs = append(contractPs, promise.New(ctx, func(ctx context.Context) (contractDeploy, error) {
			return fetchContractDeploy(ctx, spec)
		}))
	}

	allContracts, err := promise.All(contractPs...).Await(ctx)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// Race：谁先就绪用谁（对应 Promise.race）。
	raced, err := promise.Race(
		promise.New(ctx, utils.Delayed("slow", 80*time.Millisecond)),
		promise.New(ctx, utils.Delayed("fast", 10*time.Millisecond)),
	).Await(ctx)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// Reject：已经失败的 Promise。
	_, rejectErr := promise.Reject[string](errors.New("demo reject")).Await(ctx)

	c.OK(
		map[string]any{
			"newAwait":     first,
			"sharedAgain":  again,
			"keeshStatus":  keeshStatus,
			"allContracts": allContracts,
			"race":         raced,
			"reject":       rejectErr.Error(),
		},
	)
}

type contractSpec struct {
	Name     string
	Suite    string
	Address  string
	TxHash   string
	Deployer string
	Block    uint64
}

type contractDeploy struct {
	Name        string `json:"name"`
	Suite       string `json:"suite"`
	Address     string `json:"address"`
	Deployer    string `json:"deployer"`
	BlockNumber uint64 `json:"blockNumber"`
	Transaction string `json:"transaction"`
}

type deployFile struct {
	Address     string                 `json:"address"`
	Contract    string                 `json:"contract"`
	Deployer    string                 `json:"deployer"`
	Signer      string                 `json:"signer"`
	TxHash      *string                `json:"txHash"`
	BlockNumber *uint64                `json:"blockNumber"`
	Contracts   map[string]deployEntry `json:"contracts"`
}

type deployEntry struct {
	Address     string  `json:"address"`
	Deployer    string  `json:"deployer"`
	TxHash      *string `json:"txHash"`
	BlockNumber *uint64 `json:"blockNumber"`
}

func fetchJSONRPCHeight(ctx context.Context) (ethNodeHeight, error) {
	result, err := callJSONRPC(ctx, "eth_blockNumber", nil)

	if err != nil {
		return ethNodeHeight{}, err
	}

	var hex string

	if err := json.Unmarshal(result, &hex); err != nil {
		return ethNodeHeight{}, err
	}

	height, err := parseHexUint(hex)

	if err != nil {
		return ethNodeHeight{}, fmt.Errorf("jsonrpc height %q: %w", hex, err)
	}

	return ethNodeHeight{Source: "json-rpc", Height: height, Hex: hex}, nil
}

func fetchBeaconHead(ctx context.Context) (ethNodeHeight, error) {
	_, body, err := httpx.HttpDo(ctx, http.MethodGet, ethBeaconURL, nil)

	if err != nil {
		return ethNodeHeight{}, err
	}

	var resp struct {
		Data struct {
			Root   string `json:"root"`
			Header struct {
				Message struct {
					Slot string `json:"slot"`
				} `json:"message"`
			} `json:"header"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return ethNodeHeight{}, err
	}

	height, err := strconv.ParseUint(resp.Data.Header.Message.Slot, 10, 64)
	if err != nil {
		return ethNodeHeight{}, fmt.Errorf("beacon slot %q: %w", resp.Data.Header.Message.Slot, err)
	}

	return ethNodeHeight{Source: "beacon", Height: height, Root: resp.Data.Root}, nil
}

func callJSONRPC(ctx context.Context, method string, params []any) (json.RawMessage, error) {
	if params == nil {
		params = []any{}
	}

	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})

	if err != nil {
		return nil, err
	}

	_, body, err := httpx.HttpDo(ctx, http.MethodPost, ethJSONRPCURL, payload)

	if err != nil {
		return nil, err
	}

	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}

	if resp.Error != nil {
		return nil, fmt.Errorf("jsonrpc %s: %s", method, resp.Error.Message)
	}

	return resp.Result, nil
}

func parseHexUint(s string) (uint64, error) {
	return strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
}

func listKeeshContracts() ([]contractSpec, error) {
	var out []contractSpec

	err := filepath.WalkDir(keeshContractsDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			if d.Name() == "upstream" {
				return filepath.SkipDir
			}

			return nil
		}

		name := d.Name()

		if !strings.HasPrefix(name, "keesh-testnet") || !strings.HasSuffix(name, ".json") {
			return nil
		}

		if !strings.Contains(filepath.ToSlash(path), "/deployments/") {
			return nil
		}

		specs, err := parseDeployFile(path)

		if err != nil {
			return err
		}

		out = append(out, specs...)

		return nil
	})

	if err != nil {
		return nil, err
	}

	sort.Slice(
		out,
		func(i, j int) bool {
			if out[i].Suite != out[j].Suite {
				return out[i].Suite < out[j].Suite
			}

			return out[i].Name < out[j].Name
		},
	)

	return out, nil
}

func parseDeployFile(path string) ([]contractSpec, error) {
	raw, err := os.ReadFile(path)

	if err != nil {
		return nil, err
	}

	var file deployFile

	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	suite := contractSuite(path)
	fallback := contractSpec{
		Suite:    suite,
		Deployer: firstNonEmpty(file.Deployer, file.Signer),
		TxHash:   derefString(file.TxHash),
		Block:    derefUint(file.BlockNumber),
	}

	if len(file.Contracts) > 0 {
		out := make([]contractSpec, 0, len(file.Contracts))

		for name, row := range file.Contracts {
			if row.Address == "" {
				continue
			}

			out = append(out, contractSpec{
				Name:     name,
				Suite:    suite,
				Address:  row.Address,
				TxHash:   derefString(row.TxHash),
				Deployer: firstNonEmpty(row.Deployer, fallback.Deployer),
				Block:    derefUint(row.BlockNumber),
			})
		}

		return out, nil
	}

	if file.Address == "" {
		return nil, nil
	}

	fallback.Name = firstNonEmpty(file.Contract, filepath.Base(suite))
	fallback.Address = file.Address

	return []contractSpec{fallback}, nil
}

func contractSuite(path string) string {
	rel, err := filepath.Rel(keeshContractsDir, path)

	if err != nil {
		return path
	}

	return filepath.ToSlash(filepath.Dir(filepath.Dir(rel)))
}

func fetchContractDeploy(ctx context.Context, spec contractSpec) (contractDeploy, error) {
	out := contractDeploy{
		Name:     spec.Name,
		Suite:    spec.Suite,
		Address:  spec.Address,
		Deployer: spec.Deployer,
	}

	if spec.TxHash != "" {
		result, err := callJSONRPC(ctx, "eth_getTransactionReceipt", []any{spec.TxHash})

		if err != nil {
			return out, fmt.Errorf("%s: %w", spec.Name, err)
		}

		if string(result) == "null" {
			return out, fmt.Errorf("%s: receipt not found for %s", spec.Name, spec.TxHash)
		}

		var rec struct {
			From            string `json:"from"`
			BlockNumber     string `json:"blockNumber"`
			TransactionHash string `json:"transactionHash"`
			Status          string `json:"status"`
		}

		if err := json.Unmarshal(result, &rec); err != nil {
			return out, fmt.Errorf("%s: %w", spec.Name, err)
		}

		if rec.Status != "" && rec.Status != "0x1" {
			return out, fmt.Errorf("%s: deploy tx failed", spec.Name)
		}

		block, err := parseHexUint(rec.BlockNumber)

		if err != nil {
			return out, fmt.Errorf("%s: block %q: %w", spec.Name, rec.BlockNumber, err)
		}

		if out.Deployer == "" {
			out.Deployer = rec.From
		}

		out.BlockNumber = block
		out.Transaction = rec.TransactionHash

		return out, nil
	}

	result, err := callJSONRPC(ctx, "eth_getCode", []any{spec.Address, "latest"})

	if err != nil {
		return out, fmt.Errorf("%s: %w", spec.Name, err)
	}

	var code string

	if err := json.Unmarshal(result, &code); err != nil {
		return out, fmt.Errorf("%s: %w", spec.Name, err)
	}

	if code == "" || code == "0x" {
		return out, fmt.Errorf("%s: no code at %s", spec.Name, spec.Address)
	}

	out.BlockNumber = spec.Block
	out.Transaction = spec.TxHash

	return out, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

func derefUint(n *uint64) uint64 {
	if n == nil {
		return 0
	}

	return *n
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}

	return ""
}
