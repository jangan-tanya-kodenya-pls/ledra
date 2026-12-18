package nodeclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang-blockchain/internal/blockchain"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/smartcontract"
)

var _ blockchain.PeerClient = (*Client)(nil)

// ErrNotFound indicates a 404 response from an internal node endpoint.
var ErrNotFound = errors.New("not found on node")

// TxStatusResponse matches GET /internal/tx/{hash} (Section 12.4).
type TxStatusResponse struct {
	Status      string                 `json:"status"` // PENDING | COMMITTED
	BlockHeight uint64                 `json:"block_height,omitempty"`
	Tx          blockchain.Transaction `json:"tx"`
	Receipt     *blockchain.Receipt    `json:"receipt,omitempty"`
}

// ValidatorsResponse matches GET /p2p/validators: the on-chain validator set plus the current slot leader.
type ValidatorsResponse struct {
	blockchain.ValidatorSetSnapshot
	SlotLeader string `json:"slot_leader"`
}

// Client talks to internal node endpoints over HTTP using X-Node-Key authentication.
type Client struct {
	nodeURLs   []string
	apiKey     string
	httpClient *http.Client

	mu           sync.RWMutex
	preferredURL string
}

// New constructs a Client targeting nodeURLs with apiKey and request timeout.
func New(nodeURLs []string, apiKey string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return NewWithHTTPClient(nodeURLs, apiKey, &http.Client{
		Timeout: timeout,
	})
}

// NewWithHTTPClient constructs a Client with a caller-provided *http.Client.
func NewWithHTTPClient(nodeURLs []string, apiKey string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	cleaned := make([]string, 0, len(nodeURLs))
	for _, u := range nodeURLs {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u != "" {
			cleaned = append(cleaned, u)
		}
	}
	return &Client{
		nodeURLs:   cleaned,
		apiKey:     apiKey,
		httpClient: httpClient,
	}
}

// NodeURLs returns the configured list of node base URLs.
func (c *Client) NodeURLs() []string {
	out := make([]string, len(c.nodeURLs))
	copy(out, c.nodeURLs)
	return out
}

// ForwardTx implements blockchain.PeerClient by posting tx to peerURL/internal/tx.
func (c *Client) ForwardTx(ctx context.Context, peerURL string, tx blockchain.Transaction) error {
	var resp struct {
		TxHash string `json:"tx_hash"`
	}
	return c.doJSON(ctx, http.MethodPost, peerURL+"/internal/tx", tx, &resp)
}

// RelayTx implements blockchain.PeerClient by relaying a signed tx to a peer's mempool (no re-relay).
func (c *Client) RelayTx(ctx context.Context, peerURL string, tx blockchain.Transaction) error {
	return c.doJSON(ctx, http.MethodPost, peerURL+"/p2p/tx", tx, nil)
}

// GetLock implements blockchain.PeerClient: the block a validator voted for at height, or nil if none.
func (c *Client) GetLock(ctx context.Context, peerURL string, height uint64) (*blockchain.Block, error) {
	var blk blockchain.Block
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/p2p/consensus/lock?height=%d", peerURL, height), nil, &blk)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &blk, nil
}

// ProposeBlock implements blockchain.PeerClient by posting a signed candidate block to a validator.
func (c *Client) ProposeBlock(ctx context.Context, peerURL string, block blockchain.Block) (blockchain.Vote, error) {
	var vote blockchain.Vote
	if err := c.doJSON(ctx, http.MethodPost, peerURL+"/p2p/consensus/propose", block, &vote); err != nil {
		return blockchain.Vote{}, err
	}
	return vote, nil
}

// CommitBlock implements blockchain.PeerClient by broadcasting a quorum-signed block to a validator.
func (c *Client) CommitBlock(ctx context.Context, peerURL string, block blockchain.Block) error {
	return c.doJSON(ctx, http.MethodPost, peerURL+"/p2p/consensus/commit", block, nil)
}

// GetHead implements blockchain.PeerClient by fetching GET /internal/chain/head from peerURL.
func (c *Client) GetHead(ctx context.Context, peerURL string) (blockchain.HeadInfo, error) {
	var info blockchain.HeadInfo
	if err := c.doJSON(ctx, http.MethodGet, peerURL+"/p2p/head", nil, &info); err != nil {
		return blockchain.HeadInfo{}, err
	}
	return info, nil
}

// GetBlocks implements blockchain.PeerClient by fetching GET /internal/blocks?from=&limit= from peerURL.
func (c *Client) GetBlocks(ctx context.Context, peerURL string, from uint64, limit int) ([]blockchain.Block, error) {
	endpoint := fmt.Sprintf("%s/p2p/blocks?from=%d&limit=%d", strings.TrimRight(peerURL, "/"), from, limit)
	var blocks []blockchain.Block
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &blocks); err != nil {
		return nil, err
	}
	if blocks == nil {
		blocks = []blockchain.Block{}
	}
	return blocks, nil
}

// VerifyChain runs full from-Store chain verification on a specific node URL.
func (c *Client) VerifyChain(ctx context.Context, nodeURL string) (blockchain.VerifyResult, error) {
	var res blockchain.VerifyResult
	if err := c.doJSON(ctx, http.MethodGet, strings.TrimRight(nodeURL, "/")+"/internal/chain/verify", nil, &res); err != nil {
		return blockchain.VerifyResult{}, err
	}
	return res, nil
}

// PingAny checks whether at least one configured node responds 200 on /healthz.
func (c *Client) PingAny(ctx context.Context) error {
	var lastErr error
	for _, base := range c.nodeURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
		if err != nil {
			lastErr = err
			continue
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return nil
		}
		lastErr = fmt.Errorf("node %s healthz status %d", base, resp.StatusCode)
	}
	if lastErr == nil {
		return internalhttp.NewDomainError(internalhttp.ErrNodeUnavailable, "no nodes configured", nil)
	}
	return &internalhttp.DomainError{
		Code:    internalhttp.ErrNodeUnavailable,
		Message: "no blockchain nodes reachable",
		Err:     lastErr,
	}
}

// SubmitTx submits a signed transaction trying configured node URLs in order with fallback.
func (c *Client) SubmitTx(ctx context.Context, tx blockchain.Transaction) (string, error) {
	var lastErr error
	for _, base := range c.orderedNodeURLs() {
		var out struct {
			TxHash string `json:"tx_hash"`
		}
		err := c.doJSON(ctx, http.MethodPost, base+"/internal/tx", tx, &out)
		if err == nil {
			c.setPreferredURL(base)
			return out.TxHash, nil
		}
		var coded *blockchain.CodedError
		if errors.As(err, &coded) {
			// Stateless validation errors or explicit leader unavailable should be returned directly.
			if coded.ErrorCode() == blockchain.ErrCodeLeaderUnavailable {
				lastErr = coded
				continue
			}
			return "", coded
		}
		lastErr = err
	}
	if lastErr != nil {
		var coded *blockchain.CodedError
		if errors.As(lastErr, &coded) {
			return "", coded
		}
	}
	return "", &internalhttp.DomainError{
		Code:    internalhttp.ErrLeaderUnavailable,
		Message: "failed to submit transaction to blockchain nodes",
		Err:     lastErr,
	}
}

// GetTx fetches transaction status (PENDING or COMMITTED), checking across nodes so a lagging
// node does not hide a committed transaction.
func (c *Client) GetTx(ctx context.Context, hash string) (TxStatusResponse, error) {
	var (
		pendingResp TxStatusResponse
		havePending bool
		sawNotFound bool
		lastErr     error
	)
	for _, base := range c.orderedNodeURLs() {
		if ctx.Err() != nil {
			return TxStatusResponse{}, ctx.Err()
		}
		var res TxStatusResponse
		err := c.doJSON(ctx, http.MethodGet, base+"/internal/tx/"+url.PathEscape(hash), nil, &res)
		if err == nil {
			if res.Status == "COMMITTED" {
				c.setPreferredURL(base)
				return res, nil
			}
			if !havePending {
				pendingResp = res
				havePending = true
			}
			continue
		}
		if errors.Is(err, ErrNotFound) {
			sawNotFound = true
			continue
		}
		var coded *blockchain.CodedError
		if errors.As(err, &coded) {
			return TxStatusResponse{}, coded
		}
		lastErr = err
	}
	if havePending {
		return pendingResp, nil
	}
	if sawNotFound {
		return TxStatusResponse{}, ErrNotFound
	}
	if lastErr == nil {
		return TxStatusResponse{}, internalhttp.NewDomainError(internalhttp.ErrNodeUnavailable, "no blockchain nodes configured", nil)
	}
	return TxStatusResponse{}, &internalhttp.DomainError{
		Code:    internalhttp.ErrNodeUnavailable,
		Message: "all blockchain nodes unavailable",
		Err:     lastErr,
	}
}

// GetAnyHead queries all configured nodes and returns the chain head with the highest height.
func (c *Client) GetAnyHead(ctx context.Context) (blockchain.HeadInfo, error) {
	if len(c.nodeURLs) == 0 {
		return blockchain.HeadInfo{}, internalhttp.NewDomainError(internalhttp.ErrNodeUnavailable, "no blockchain nodes configured", nil)
	}

	type headResult struct {
		head blockchain.HeadInfo
		err  error
	}
	results := make([]headResult, len(c.nodeURLs))
	var wg sync.WaitGroup
	for i, base := range c.nodeURLs {
		wg.Add(1)
		go func(idx int, nodeURL string) {
			defer wg.Done()
			var out blockchain.HeadInfo
			err := c.doJSON(ctx, http.MethodGet, nodeURL+"/internal/chain/head", nil, &out)
			results[idx] = headResult{head: out, err: err}
		}(i, base)
	}
	wg.Wait()

	bestIdx := -1
	var firstCoded *blockchain.CodedError
	var lastErr error
	for i, r := range results {
		if r.err == nil {
			if bestIdx == -1 || r.head.Height > results[bestIdx].head.Height {
				bestIdx = i
			}
			continue
		}
		if firstCoded == nil {
			var coded *blockchain.CodedError
			if errors.As(r.err, &coded) {
				firstCoded = coded
			}
		}
		lastErr = r.err
	}
	if bestIdx >= 0 {
		c.setPreferredURL(c.nodeURLs[bestIdx])
		return results[bestIdx].head, nil
	}
	if firstCoded != nil {
		return blockchain.HeadInfo{}, firstCoded
	}
	if ctx.Err() != nil {
		return blockchain.HeadInfo{}, ctx.Err()
	}
	return blockchain.HeadInfo{}, &internalhttp.DomainError{
		Code:    internalhttp.ErrNodeUnavailable,
		Message: "all blockchain nodes unavailable",
		Err:     lastErr,
	}
}

// GetValidators fetches the on-chain validator set, applications and votes from the first reachable node.
func (c *Client) GetValidators(ctx context.Context) (ValidatorsResponse, error) {
	var out ValidatorsResponse
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/p2p/validators", nil, &out)
	})
	return out, err
}

// GetBlock fetches a block by height, falling back past lagging nodes that return 404.
func (c *Client) GetBlock(ctx context.Context, height uint64) (blockchain.Block, error) {
	var out blockchain.Block
	err := c.withNotFoundFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/internal/blocks/%d", base, height), nil, &out)
	})
	return out, err
}

// GetRangeBlocks fetches a range of blocks, falling back past lagging nodes when from > 0 returns empty.
func (c *Client) GetRangeBlocks(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error) {
	var (
		sawEmpty    bool
		sawNotFound bool
		lastErr     error
	)
	for _, base := range c.orderedNodeURLs() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		blocks, err := c.GetBlocks(ctx, base, from, limit)
		if err == nil {
			if len(blocks) > 0 || from == 0 {
				c.setPreferredURL(base)
				return blocks, nil
			}
			sawEmpty = true
			continue
		}
		if errors.Is(err, ErrNotFound) {
			sawNotFound = true
			continue
		}
		var coded *blockchain.CodedError
		if errors.As(err, &coded) {
			return nil, coded
		}
		lastErr = err
	}
	if sawEmpty {
		return []blockchain.Block{}, nil
	}
	if sawNotFound {
		return nil, ErrNotFound
	}
	if lastErr == nil {
		return nil, internalhttp.NewDomainError(internalhttp.ErrNodeUnavailable, "no blockchain nodes configured", nil)
	}
	return nil, &internalhttp.DomainError{
		Code:    internalhttp.ErrNodeUnavailable,
		Message: "all blockchain nodes unavailable",
		Err:     lastErr,
	}
}

// SimulateTx runs a dry-run smart contract simulation against committed state on a node.
func (c *Client) SimulateTx(ctx context.Context, tx blockchain.Transaction) (blockchain.Receipt, error) {
	var out blockchain.Receipt
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodPost, base+"/internal/contract/simulate", tx, &out)
	})
	return out, err
}

// ListProjects returns all committed projects from a node.
func (c *Client) ListProjects(ctx context.Context) ([]*smartcontract.Project, error) {
	var out []*smartcontract.Project
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/internal/state/projects", nil, &out)
	})
	if out == nil {
		out = []*smartcontract.Project{}
	}
	return out, err
}

// GetProject returns a committed project by ID, falling back past lagging nodes that return 404.
func (c *Client) GetProject(ctx context.Context, id string) (*smartcontract.Project, error) {
	var out smartcontract.Project
	err := c.withNotFoundFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/internal/state/projects/"+url.PathEscape(id), nil, &out)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetProjectTxs returns all committed transactions (including REJECTED) for a project.
func (c *Client) GetProjectTxs(ctx context.Context, id string) ([]blockchain.TxLocation, error) {
	var out []blockchain.TxLocation
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/internal/state/projects/"+url.PathEscape(id)+"/txs", nil, &out)
	})
	if out == nil {
		out = []blockchain.TxLocation{}
	}
	return out, err
}

// GetProjectDocuments returns all registered documents for a project.
func (c *Client) GetProjectDocuments(ctx context.Context, id string) ([]*smartcontract.Document, error) {
	var out []*smartcontract.Document
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/internal/state/projects/"+url.PathEscape(id)+"/documents", nil, &out)
	})
	if out == nil {
		out = []*smartcontract.Document{}
	}
	return out, err
}

// GetRejections returns all REJECTED transactions, optionally filtered by projectID.
func (c *Client) GetRejections(ctx context.Context, projectID string) ([]blockchain.TxLocation, error) {
	q := url.Values{}
	if projectID != "" {
		q.Set("project_id", projectID)
	}
	suffix := "/internal/state/rejections"
	if encoded := q.Encode(); encoded != "" {
		suffix += "?" + encoded
	}
	var out []blockchain.TxLocation
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+suffix, nil, &out)
	})
	if out == nil {
		out = []blockchain.TxLocation{}
	}
	return out, err
}

// ListPayments returns committed payments filtered by optional comma-separated status and projectID.
func (c *Client) ListPayments(ctx context.Context, statusFilter, projectID string) ([]*smartcontract.Payment, error) {
	q := url.Values{}
	if statusFilter != "" {
		q.Set("status", statusFilter)
	}
	if projectID != "" {
		q.Set("project_id", projectID)
	}
	suffix := "/internal/state/payments"
	if encoded := q.Encode(); encoded != "" {
		suffix += "?" + encoded
	}
	var out []*smartcontract.Payment
	err := c.withFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+suffix, nil, &out)
	})
	if out == nil {
		out = []*smartcontract.Payment{}
	}
	return out, err
}

// GetPayment returns a committed payment by payment_id, falling back past lagging nodes that return 404.
func (c *Client) GetPayment(ctx context.Context, id string) (*smartcontract.Payment, error) {
	var out smartcontract.Payment
	err := c.withNotFoundFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/internal/state/payments/"+url.PathEscape(id), nil, &out)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetDocument returns an on-chain document registration by sha256, falling back past lagging nodes that return 404.
func (c *Client) GetDocument(ctx context.Context, sha256Hex string) (*smartcontract.Document, error) {
	var out smartcontract.Document
	err := c.withNotFoundFallback(ctx, func(base string) error {
		return c.doJSON(ctx, http.MethodGet, base+"/internal/state/documents/"+url.PathEscape(sha256Hex), nil, &out)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) setPreferredURL(base string) {
	c.mu.Lock()
	c.preferredURL = base
	c.mu.Unlock()
}

func (c *Client) orderedNodeURLs() []string {
	c.mu.RLock()
	pref := c.preferredURL
	c.mu.RUnlock()

	if pref == "" || len(c.nodeURLs) <= 1 {
		return c.nodeURLs
	}
	out := make([]string, 0, len(c.nodeURLs))
	found := false
	for _, u := range c.nodeURLs {
		if u == pref && !found {
			found = true
			continue
		}
		out = append(out, u)
	}
	if !found {
		return c.nodeURLs
	}
	return append([]string{pref}, out...)
}

func (c *Client) withFallback(ctx context.Context, fn func(base string) error) error {
	return c.fallbackLoop(ctx, true, fn)
}

func (c *Client) withNotFoundFallback(ctx context.Context, fn func(base string) error) error {
	return c.fallbackLoop(ctx, false, fn)
}

func (c *Client) fallbackLoop(ctx context.Context, stopOnNotFound bool, fn func(base string) error) error {
	var (
		sawNotFound bool
		lastErr     error
	)
	for _, base := range c.orderedNodeURLs() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := fn(base)
		if err == nil {
			c.setPreferredURL(base)
			return nil
		}
		if errors.Is(err, ErrNotFound) {
			if stopOnNotFound {
				return err
			}
			sawNotFound = true
			continue
		}
		var coded *blockchain.CodedError
		if errors.As(err, &coded) {
			return coded
		}
		lastErr = err
	}
	if sawNotFound {
		return ErrNotFound
	}
	if lastErr == nil {
		return internalhttp.NewDomainError(internalhttp.ErrNodeUnavailable, "no blockchain nodes configured", nil)
	}
	return &internalhttp.DomainError{
		Code:    internalhttp.ErrNodeUnavailable,
		Message: "all blockchain nodes unavailable",
		Err:     lastErr,
	}
}

func (c *Client) doJSON(ctx context.Context, method, fullURL string, reqBody any, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return fmt.Errorf("build request %s %s: %w", method, fullURL, err)
	}
	req.Header.Set("X-Node-Key", c.apiKey)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http %s %s: %w", method, fullURL, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response %s %s: %w", method, fullURL, err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}

	if resp.StatusCode >= 400 {
		var env struct {
			Error *internalhttp.APIError `json:"error"`
		}
		if err := json.Unmarshal(respBytes, &env); err == nil && env.Error != nil && env.Error.Code != "" {
			return &blockchain.CodedError{
				Code:    env.Error.Code,
				Message: env.Error.Message,
			}
		}
		return fmt.Errorf("node %s %s returned status %s: %s", method, fullURL, strconv.Itoa(resp.StatusCode), strings.TrimSpace(string(respBytes)))
	}

	if out == nil || len(respBytes) == 0 {
		return nil
	}

	var env struct {
		Data  json.RawMessage        `json:"data"`
		Error *internalhttp.APIError `json:"error"`
	}
	if err := json.Unmarshal(respBytes, &env); err == nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode enveloped response %s: %w", fullURL, err)
		}
		return nil
	}

	if err := json.Unmarshal(respBytes, out); err != nil {
		return fmt.Errorf("decode response %s: %w", fullURL, err)
	}
	return nil
}
